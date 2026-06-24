# Interview Phase Refactor

Make the Interview phase a proper course phase microservice with no special-case branches in core. Today it is a hybrid: own process, own DB, own HTTP server, real `base_url` — but the score it produces lives in core's DB and is wired into downstream phases via hardcoded SQL, not via the generic data graph + REST mechanism every other microservice uses.

**Why:** Special cases for Interview are spread across migrations, the seed code, core SQL, and the Interview frontend. They are load-bearing for matching/score-handling today, and they break the "every microservice owns its DTOs" invariant the rest of the platform relies on. Removing them is a prerequisite for treating Interview like Assessment / Team Allocation / etc.

## Current state — inventory of special cases

1. **`base_url` is a real URL, not `'core'`.** `servers/core/coursePhaseType/initializeTypes.go:38-41` (`initInterview`) seeds Interview with `http://localhost:8087/interview/api` (dev) or `{CORE_HOST}/interview/api` (prod). Stale dumps (`full_db.sql`, `copy_course_test.sql`) and migration 0011's transitional `UPDATE … SET base_url='core'` are misleading — live seed code writes the real URL. The column-level default `'core'` (migration 0011 line 63) is a fallback, not the truth for Interview.

2. **`endpoint_path = 'core'` is the actual per-DTO routing override** — *not* `base_url`. `initInterview()` lines 96 and 110 set `EndpointPath: "core"` on the `score` and `scoreLevel` provided outputs. This is what makes downstream phases source those DTOs from core's DB instead of calling Interview's microservice. `base_url` and `endpoint_path` are two independent routing decisions; Interview deliberately splits them today.

3. **Frontend writes the score straight to core.** `clients/interview_component/src/interview/components/InterviewCard.tsx:133-143` calls core's `course_phase_participation` mutate with `restrictedData: { score }`. The Interview backend never sees the score on the way in.

4. **Score lives in core's DB.** `course_phase_participation.restricted_data` JSONB column under key `'score'`. The Interview microservice's own DB (`servers/interview/db/`) only has `interview_slot` and `interview_assignment` — scheduling logistics, no scoring.

5. **Hardcoded SQL special-case in the data graph.** `servers/core/db/query/course_phase_participation.sql:226` excludes Interview (and Application) from the generic predecessor-meta-data path with `NOT IN ('Application', 'Interview')`. Lines 233-266 are the Interview-specific branch that reads `pcpp.restricted_data -> 'score'` and feeds it to downstream phases (notably Matching).

6. **`scoreLevel` categorization is computed in core SQL.** Same block, lines 249-263. Thresholds (`1.5 / 2.5 / 3.5 / 4.5` → `veryGood / good / ok / bad / veryBad`) live inside the core SQL CASE expression. This logic belongs in the Interview backend if Interview becomes a real microservice — at minimum it has to move out of `course_phase_participation.sql`.

7. **Privacy export endpoint already registered, but currently exports nothing meaningful.** `servers/interview/privacy/main.go:13` registers `PrivacyDataExportHandler` via `RegisterPrivacyDataExportEndpoint`. The endpoint returns 204 on dev because the score isn't in Interview's DB. Once the score moves, this endpoint becomes the legitimate source of Interview's privacy export rather than a stub.

8. **Migration 0011 legacy gotcha.** `servers/core/db/migration/0011_inter_phase_communication.up.sql:187-192` sets `base_url='core'` for Interview *if* the row pre-exists. On a fresh DB this is a no-op (`initInterview` creates the row afterwards with the real URL), but on legacy instances that had Interview before the column was added, the migration sets `'core'` and `initInterview`'s `if !exists` guard means the seeder never corrects it. Worth checking actual prod DB state rather than assuming.

9. **Application is the sister case.** It's the other name in the `NOT IN ('Application', 'Interview')` exclusion at participation.sql:226. Application also has `base_url='core'` (`servers/core/applicationAdministration/main.go:66`) and lives entirely inside core, so it's a different kind of special case — but if anyone ever wants to make the data graph fully generic, Application has to be unwound too.

## What the refactor entails

- Move score persistence into Interview's own DB (new table, migration).
- Have the Interview frontend POST the score to the Interview backend, not to core's participation endpoint.
- Move the `scoreLevel` derivation out of `course_phase_participation.sql` into Interview backend code (or into the score DTO contract itself).
- Change `EndpointPath` for `score` and `scoreLevel` from `"core"` to the actual Interview microservice path in `initInterview()`.
- Delete the Interview-specific branch in `course_phase_participation.sql:233-266` and remove `'Interview'` from the `NOT IN (...)` exclusion at line 226. Downstream phases (Matching) then read the score via the generic data-graph REST path that every other microservice already uses.
- Implement the actual REST GET endpoint on Interview that serves the `score` and `scoreLevel` DTOs (matching the data-graph contract that core uses to fetch from other microservices today — look at how Assessment / Team Allocation respond for the same pattern).
