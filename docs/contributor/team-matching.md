---
sidebar_position: 11
---

# Team Matching

The Team Allocation phase matches students to teams natively. The Go service `servers/team_allocation` owns the data, the solver, the live collaboration, and the publish flow. The client `clients/team_allocation_component` provides the pages. The external TEASE tool is gone. For the lecturer view see the [user guide](/user/team_allocation).

## Code Layout

| Path | Content |
| --- | --- |
| `servers/team_allocation/matching/` | Service: config, constraints, workspace, ops, runs, save, publish, events, student view |
| `servers/team_allocation/matching/engine/` | Pure Go solver. No database, no HTTP |
| `servers/team_allocation/matching/matchingDTO/` | Request and response types, mirrored by the client interfaces |
| `servers/team_allocation/caller/` | Who calls a route, from the token user: `IsStudentOnly` (student views show the published state) and the name recorded for changes by hand |
| `servers/team_allocation/team/import.go` | CSV import of teams, sizes, and project constraints |
| `servers/team_allocation/db/migration/0012_native_matching.up.sql` | Schema and TEASE data migration |
| `servers/core/db/migration/0037_team_allocation_optional_inputs.up.sql` | Optional phase inputs in core |
| `clients/team_allocation_component/src/team_allocation/pages/` | `TeamAllocationParticipantsPage`, `Matching`, `Statistics`, `Settings`, `StudentSurvey` |
| `clients/core/src/provide/PhaseStudentDetails.tsx` | Exposed through `core/provide`, used by the student detail dialog. `StudentNotesAndHistory` takes an optional `currentCourseId` that leaves the current course out of the history and hides the history when nothing else remains |

Routes of the client, in sidebar order: `''` (student page), `/participants`, `/matching` (`/allocations` redirects), `/statistics`, `/settings`.

The Settings page saves the matching config on its own: changes are debounced, checked with `validateMatchingConfig`, and sent one after another by `utils/saveQueue.ts`, so a slow request never overwrites a newer value. The survey timeframe saves the same way. The missing settings box at the top changes after a save, so `useKeepEditedSettingInPlace` scrolls by the shift and keeps the setting the lecturer last touched where it was; the browser's scroll anchoring does not catch it in the management console. The Statistics page reads the matching workspace, so its numbers are the draft; the survey part only loads with the survey on.

## Data Model

All tables live in the team allocation database.

| Table | Purpose |
| --- | --- |
| `team` | Gains `min_size` and `max_size` (nullable, hard when set) |
| `matching_config` | One row per phase: survey, ranking mode, skills, weights, waitlist, `seat_priority`, `lot_seed`, `level_source`, `card_attributes`, time limit, mail templates. A missing row means the defaults, and the service inserts one on first read so `lot_seed` stays stable |
| `matching_constraint` | `team_ids` (empty = every team, evaluated per team), attribute key, operator (`eq`, `neq`, `gte`, `lte`, `in`, `inList`), value (the list id for `inList`), `attribute_values` (for `in`), min and max count, `every` (then no min or max), `hard`, `weight`, `origin` (`project` or `matching`), `source` (`manual` or `import`, so a new CSV import replaces only its own constraints), `active` |
| `matching_value_list` | Named value lists per phase, like countries no member of a project may come from: `name` (unique per phase, ignoring case), `attribute_key` (only `nationality` for now), `values` (ISO 3166 alpha-2 codes) |
| `matching_draft` | The live draft: `team_id`, `waitlist_position`, `waitlist_manual`, `locked`, `changed_version`, `change_source`, `changed_by`. No row means the student is in the pool. A student is never in a team and on the waitlist |
| `matching_exclusion` | Student and team pairs a student must not be placed in |
| `matching_workspace` | Per phase: `version`, `saved_version`, `last_saved_at`, `published`, `last_published_at`, `last_run_at`, `constraints_changed_at` |
| `allocations` | The saved team per student. Later phases read it |
| `waitlist` | The saved waitlist |
| `published_placement` | What students see. All student endpoints read only this table |
| `publish_mail` | Mail claims, one row per student and publish |
| `tease_workspace` | No longer written. Kept for a later release that drops it |

The attribute catalog is not stored. The service computes it per phase from core participations (student profile, `applicationAnswers`, `devices`, `scoreLevel`, `score`), core's exported application questions and the survey. Keys are `gender`, `nationality`, `studyProgram`, `studyDegree`, `semester`, `device`, `level`, `skill:<id>`, `answer:<ref>`, and the special key `teamSize`. A key shows up once a student has a value, except `teamSize`, the level keys and the application questions. The level keys (`level` unless the level source is `none`, and `skill:<id>` while the survey asks for skills) always list all five levels, so a project can ask for "Swift at least Good" before the survey runs. Diagnosis messages name a constraint with the same labels as the client.

- **Application questions**: core lists the questions whose answers reach the phase, each multi-select one with its options (`GET /api/course_phases/{id}/exported_application_questions`). They are catalog attributes before any student answered, and an option nobody chose is listed with count 0. When core does not answer, the catalog only knows the questions from the students' answers.
- **Application answers**: `answer:<ref>` uses the question id. An answer that core exports without an id falls back to the access key. When core sends both, loading the catalog rewrites the phase's constraints and `card_attributes` from `answer:<key>` to `answer:<id>` in one statement. An access key that names two questions stays as it is.
- **Text answers** are `category` attributes. The value is the trimmed answer in lower case, the label is the first spelling. Values over 100 characters stay on the student but are not listed in the catalog.
- **Language questions**: a multi-select question whose options, the listed and the chosen ones, all lie on the language scale (ignoring case) becomes type `language` without any configuration. The scale has 7 steps, A1=1 to C2=6 and Native=7 ("Mother tongue" and "Muttersprache" too). PROMPT asks in pairs, and a pair counts as its upper step (A1/A2=2, B1/B2=4, C1/C2=6). A student gets the highest step they chose, and the catalog lists every step of the question's form, so `gte` and `lte` work as for levels. `LanguageThreshold` maps a level like `B1` to the step to compare with (4 for a question in pairs).
- **Study programs** map to core's central list (`GET /api/study-programs`) by name or short name, ignoring case and surrounding spaces. Anything else becomes `Other`. When core does not answer or lists no programs, the students keep their own values.

A student matches a constraint as follows: `eq` needs one equal value, `neq` needs no equal value (a student without values matches), `gte` and `lte` compare the first value as a number, `in` and `inList` need one of their values (the service resolves an `inList` list to its values before a run), and missing or unparsable values never match. With `every`, every member must match, and a member without a value does not; the engine counts the members that do not match with at most 0, so a soft `every` costs more with every such member. A team's `min_size` and `max_size` act as an implicit hard `teamSize` constraint.

The value lists live under `/matching/value-lists` (`GET`, `POST`, `PUT /:valueListID`, `DELETE /:valueListID`) with the roles of the constraint routes. New values of a list that a constraint uses count as a constraint change. Deleting a used list answers 409 with `code: in_use` and a message naming the projects. The workspace carries `valueLists`, because the client mirrors `Matches`.

The CSV import of projects (`POST /team/import`, `?dryRun=true` for the check) follows the format in `docs/user/team_allocation_projects.md`. `team/import.go` resolves every column against the skills, the value lists and, only when a column needs it, `MatchingService.ImportCatalog` (the catalog plus core's study programs). Each constraint goes through `ValidateConstraintInput` like one from the dialog and is stored with `source = import`. A problem with the file is a `lineError` and lands in `errors` or `warnings` with its line; any other error (database, core) fails the request. Values of open attributes (devices, text answers) may be unknown with a warning, values of closed ones must exist, the options of a multi-select question included. `question:` matches the label, which is the question's title.

## Engine

`engine.Solve(ctx, Problem, progress)` is deterministic for the same problem and seed. The cost is compared tier by tier, so no weight can trade a hard rule or a seat for preferences:

1. Hard violations (locks, exclusions, team sizes, hard constraints)
2. Seats (with `seat_priority=level` the value of a seat grows with the student's level, ties by lot rank)
3. Preferences (`preference_weight * (K - rank + 1) / K`) minus soft penalties (`constraint_weight * weight * distance to the bound`)

The solver builds a greedy start, improves it with simulated annealing over moves and swaps, then applies cyclic exchanges (Bellman-Ford on a team graph). The iteration count depends on the number of students, not on the clock, which keeps results reproducible. The time limit only cuts runs on slow machines. `Diagnose` checks capacity, minimum sizes, hard minimums against matching students, hard `every` rules against the minimum sizes of their teams, and conflicts of locks and exclusions before the run. After an infeasible run the result lists the broken hard rules. The tests include 1000 students by 150 teams.

## Live Collaboration

`POST /matching/ops` applies a batch of ops (`move`, `waitlist`, `lock`, `exclude`, `reset`) in one transaction and bumps the workspace version once. Students named by an op count as changed by hand from that version (`changed_version`). The route skips the audit log (`audit.Skip()`), because every drag sends ops; save and publish are audited.

`GET /matching/events` is a Server-Sent Events stream with a heartbeat comment every 20 seconds. The client reads it with `fetch` and the normal `Authorization` header. The stream ends 30 seconds after the access token expires, when core has renewed it (after 5 minutes if the expiry cannot be read), and the client reconnects at once with the fresh token, so the auth middleware checks the role again. Events:

| Event | Payload |
| --- | --- |
| `hello` | `version`, `clientId` |
| `ops` | version, actor, changed placements and exclusions, change counts |
| `workspace` | version and a reason (`applied`, `constraints`, `teams`, `config`, `reset`). Clients refetch |
| `presence` | Distinct connected users |
| `run` | The run status |
| `saved`, `published` | Timestamps and actor |

The client applies an `ops` event when its version is exactly the local one plus one. It ignores older versions (its own echo) and refetches on a gap.

**One-instance limit.** The `eventHub` and the run registry live in process memory. They work only when the service runs as a single instance. Running several instances needs a shared channel, such as Postgres LISTEN/NOTIFY, and a shared run store. A slow subscriber misses events when its buffer is full and recovers through the version gap.

## Run Lifecycle

`POST /matching/run` builds the problem from the draft and starts the solver in the background. There is at most one running run per phase (409 otherwise). The latest run is kept in memory, so a restart only costs one more click.

States: `running`, then `done`, `failed`, or `cancelled`, then `applied` or `discarded`. A run is `stale` when teams, constraints, or config changed since it started (compared via `constraints_changed_at`). `POST /matching/run/apply` returns 409 with `code: stale` unless `force` is set. Conflicts the client handles carry a `code` (`stale`, `unsaved_changes`, `in_use`) next to the message, so the client never compares message text. A failed core request answers 502 with a generic message; the details stay in the log. Students whose draft row has `changed_version` above the run's start version keep their place. The rest take the proposal. Applying is one op batch with one new version and a `workspace` event.

## Save and Publish

**Save** (`POST /matching/save`) replaces `allocations` (with student names) and `waitlist` from the draft in one transaction, only for students who participate in the phase. It sets `saved_version` and emits `saved`.

**Publish** (`POST /matching/publish`, body `{ sendMail }`) works on the saved state:

1. Reject with 409 when the draft has unsaved changes.
2. In one transaction, replace `published_placement` from `allocations` and `waitlist`, mark the workspace published, and pick the mail recipients. The first publish mails everyone placed or waitlisted. Later publishes mail students whose placement kind changed against the previous published state. The change template goes to students who were mailed before. The recipients are claimed in `publish_mail`.
3. After the commit (with a context that survives a client disconnect), send the mails through core `POST /mailing/:coursePhaseID/manual`. The service fills its own placeholders (`coursePhaseName`, `teamName`, `placement`, `waitlistPosition`, `waitlistTotal`) before it sends, HTML-escaped in the content and as they are in the plain text subject, and leaves core's placeholders such as `{{firstName}}` to core. One request carries one filled template, so the service groups recipients by identical values. Claims of mails that surely failed are released. When the outcome is unknown the claims stay, because a missing change mail beats a second publish mail. The preview's `mails` counts the recipients a publish would pick now, so the client keeps **Publish** open after a publish to resend released mails.
4. Set pass status **passed** for every placed student through core `PUT /course_phases/:id/participations` with the lecturer's token. A failure is logged and reported as zero passed.
5. Emit `published`.

`GET /matching/publish/preview` reports the counts and the `removedButPassed` students. `POST /matching/waitlist/close` sets the saved waitlist to **failed**. Students are never reset to not assessed automatically.

`GET /matching/me` and `GET /allocation/:id` return the published placement to students. A student only gets their own: `GET /allocation` lists only their allocation, `GET /allocation/:id` answers 403 for anyone else, and `GET /team` lists only the team they are in, with its published members and tutors. Later phases that read teams with a student token (assessment, certificate, presentation) only need that team. Lecturers, editors, and services see the saved allocation and every team. A missing team yields the response that `promptSDK.ResolveParticipation` treats as no value.

## Core Changes

- Migration `0037` makes the Team Allocation inputs `applicationAnswers`, `devices`, and `scoreLevel` optional and adds an optional `score`. Core skips descriptor inserts when the phase type row exists, so the migration updates the rows. A fresh database gets the same rows from `initTeamAllocation`, which inserts them as optional.
- `core/provide` exposes `PhaseStudentDetails` next to `StudentNotesAndHistory`. It renders the detail components of the student's earlier phases.

## Copy, Privacy, and Deletion

- **Copy** (`copy/service.go`): the general settings only, so config (with a new `lot_seed`, skill and answer keys in the card attributes remapped), skills, and value lists (with new ids). Core gives the questions of a copied application new ids, so `CopiedAnswerKeys` pairs the exported questions of both phases by order, title and type. A card attribute that names a question without exactly one counterpart is dropped, and so is every one of them when core does not answer. Teams change with every course, so neither teams nor constraints are copied, not even those for every project. Also not copied: survey timeframe, answers, draft, allocations, waitlist, and the publish state.
- **Privacy export and deletion**: `matching_draft`, `matching_exclusion`, `waitlist`, `published_placement`, and `publish_mail` rows of the subject. The export contains the subject's own draft placement too, because it is their data, but not `changed_by`, which names a lecturer. The legacy `tease_workspace` names students only inside its JSON, so the export lists where the TEASE drafts put the subject (`tease_draft.json`) and the deletion removes the subject's ids from `allocations_draft` and `locked_students`.
- **Export upload**: the export uploads only to the hosts of `S3_PUBLIC_ENDPOINT` and `S3_ENDPOINT`, which core presigns for. Without either, the service logs a warning and accepts any host. Every service with a privacy export does the same (`uploadHosts.go`).
- **Phase deletion**: deletes the rows of every new table for the phase.
- **Runs in memory**: privacy and phase deletion also drop the matching runs held in memory, and a run keeps the student attributes only while it can still be applied.

## Migrating TEASE Data

Migration `0012_native_matching` runs once and deletes nothing:

- Every existing allocation becomes a draft row (`change_source = migration`), a saved allocation, and a published placement. Phases with allocations get a workspace with `published = true`, so a later publish mails only real changes.
- A TEASE draft that is newer than the last save (or exists for a phase without any allocation) becomes the draft instead. The saved and published state stays with the allocations. The workspace version is raised so the page shows unsaved changes.
- TEASE locks carry over where the draft puts the same student in the same team.
- Malformed JSON entries are skipped. TEASE constraints are not converted, because their filters do not map one to one to the new attributes.
- `tease_workspace` stays untouched and a later release drops it.

Before you remove the table, check production for phases whose TEASE draft is newer than their last save.
