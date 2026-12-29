---
sidebar_position: 6
---

# 🤖 AI Integration

PROMPT reaches language models through one service, the **AI server** (`servers/ai`). It is the only
component that talks to the model provider, Logos. Phase servers call it with their service key, the
user's Keycloak token and their own Logos key for the course phase, and it records every call in its own database
before the provider sees it. Its audit records are browsed in their own micro-frontend,
`clients/ai_component`.

Everything AI is behind one switch, `AI_ENABLED`, which is off by default.

:::warning
Do not set `AI_ENABLED=true` in production before #2290 is resolved. Switching AI off again stops
the AI server and its database, and core leaves the AI module out of its privacy fan-outs, so the
stored records are no longer purged, exported or erased.
:::

## Component Diagram

![Component diagram of the AI integration](./img/ai-integration/ai-integration.svg)

> Phase servers reach Logos only through the AI server, which records every call in its audit log
> database. The AI client, a micro-frontend loaded by the core client, browses these records. The
> phase server and client stand for any phase that uses AI. The AI server, its database and the AI
> client run only with `AI_ENABLED=true`. The MCP server is planned in #2285 (prompt-mcp, behind
> `AI_MCP`): phase servers register their tools with it, and it executes them on behalf of external
> MCP clients such as Claude Code. The diagram is an
> [Apollon](https://apollon.aet.cit.tum.de) model: import `img/ai-integration/ai-integration.json`
> there to edit it, then export JSON and SVG again.

## Decision Records

1. **Packaging.** A separate service, `servers/ai`, with its own PostgreSQL database. Core stays out
   of the model call path, so a slow or stuck model call cannot starve it. The audit UI is a
   module-federated remote of its own, `clients/ai_component`, and not part of core: it ships and
   is switched off together with the AI server.
2. **Exposure and auth.** The AI server is public under `/ai/api/course_phase/:coursePhaseID` and
   uses the unchanged prompt-sdk `AuthenticationMiddleware` (Keycloak JWKS plus core role
   resolution). The course phase id is part of the URL, the one place the middleware reads it from:
   an OpenAI-compatible body takes no extra fields. The inference routes also need a phase service
   key (`X-Prompt-Service` and `X-Prompt-Service-Token`, checked against `AI_SERVICE_KEYS` with
   prompt-sdk `serviceAuth`, the check core's audit ingest uses), so a staff token copied from the
   browser cannot call the model or put made-up content into a student's record. The calling
   service is recorded with each call. Inference and events: PromptAdmin,
   CourseLecturer, CourseEditor. Audit reads: PromptAdmin. No students, and never `PromptLecturer`,
   which the SDK lets pass for every phase (#2288).
3. **Contract.** OpenAI-compatible pass-through: `POST /v1/chat/completions` and `GET /v1/models`
   under the course phase path. PROMPT context goes into headers: `X-Prompt-Service`,
   `X-Prompt-Service-Token`, `X-Prompt-Provider-Key` and `X-Prompt-Feature` are required, `X-Prompt-Template`, `X-Prompt-Template-Version` and
   `X-Prompt-Subjects` optional. The response carries `X-Prompt-AI-Call-ID`. Prompt templates, context aggregation and identifier stripping stay in
   the calling service.
4. **Model access.** Logos only. Each phase server keeps its own Logos key per course phase and
   sends it in `X-Prompt-Provider-Key`; the AI server stores no keys. So every course can use a
   different key. The AI server is no freely usable endpoint: only phase services holding a service
   key reach the inference routes, and a call without a phase's Logos key never reaches Logos. Assessment is the pilot for a phase-owned key (#2291): lecturers set it on the
   phase's Settings page, and the assessment server stores it sealed with
   `ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS` and never returns it. A shared key for
   configuration tasks is #2289. `AI_ALLOWED_MODELS` restricts requests to models
   Logos hosts locally, because a Logos key alone does not guarantee local processing. No rate
   limiting or budget logic in the AI server: Logos meters per key.
5. **Streaming.** OpenAI SSE end to end, passed through rather than re-encoded
   (`httputil.ReverseProxy`). Clients use `fetch` plus `eventsource-parser`, because `EventSource`
   cannot send a bearer token. Calls stay inside the user's request; there is no background
   execution.
6. **Audit.** Own database, fail-closed: the record is written before the provider is called.
   Every call names its feature, which sets the content retention from a feature registry in code
   (`<phase type slug>.<feature>`, prefix enforced against the phase's type, which the AI server
   asks core for once per phase, and against the service whose key made the call). A call without a registered feature is refused, so there is no
   call without a retention. Each record keeps the caller and their role, the `iss` claim of the
   token, the requested and served model and the provider's system fingerprint where it reports
   one. Metadata retention is longer than the longest content retention. Nothing goes to core's
   `audit_log`, and phase servers mark their AI routes with `audit.Skip()`.
7. **Human oversight.** Events API for `shown`, `accepted`, `edited` (edit distance) and
   `rejected`, reported by the user who made the call. Audit reads are admin-only, under the course
   phase routes, and every content read is itself recorded. The admin page per course lives in the
   `ai_component` micro-frontend, which lists the calls one phase at a time.
8. **Privacy.** Core asks the AI server as a standalone module (`servers/core/standaloneModule`,
   a service that is not a phase type but keeps data per person) in the privacy export and
   per-student deletion fan-outs when AI is enabled. It keeps no data per course phase, so phase
   deletion does not ask it. High-risk content under erasure is access-restricted until its
   retention ends (GDPR Art. 17(3)(b)); other content is deleted immediately. Students are informed through the privacy policy (AI Act Art. 26(11));
   lecturer-facing output is labeled AI-generated (Art. 50(1)).
9. **Switch and failure behavior.** One GitHub variable, `AI_ENABLED`, off by default. The
   deployment derives the compose profile `ai` from it (AI server, its database and the AI
   client), and it is passed to core and to the phase servers that use AI. Core loads the AI
   remote only while the AI server answers healthy on `/ai/api/info`. Disabled, unreachable or
   unconfigured all mean the AI surfaces are hidden and the workflow is untouched. The chat and MCP
   components get switches of their own, `AI_CHAT` and `AI_MCP`, on top of `AI_ENABLED`, so no
   dead AI functionality ships.
10. **Regulatory stance.** Treated as high-risk under the EU AI Act (Annex III 3(b), steering the
    learning process; the Art. 6(3) exemption does not apply because condensing feedback about one
    student is profiling). Logging per Art. 12, retention of at least six months per Art. 19 and
    26(6) for high-risk features. The high-risk obligations apply from 2 December 2027.
11. **Testing.** aimock (`ghcr.io/copilotkit/aimock`) as the stub provider in the Go tests
    (testcontainers) and in the `ai` e2e shard, with shared fixtures under `e2e/fixtures/aimock`.
12. **Evaluation study data.** The study gets only an anonymized aggregate (counts, acceptance and
    edit-distance distributions, latency per feature and template version), produced by a
    documented SQL script run by an admin. Raw audit data never leaves production.

## Calling the AI Server

A stock OpenAI SDK works against the AI server: set `baseURL` to
`<host>/ai/api/course_phase/<coursePhaseID>/v1`, pass the user's Keycloak token as the API key and
the service's name and key, the phase's Logos key and the feature as default headers
(`X-Prompt-Service`, `X-Prompt-Service-Token`, `X-Prompt-Provider-Key`, `X-Prompt-Feature`). The
service key is the phase server's entry in `AI_SERVICE_KEYS`; it never goes to the browser.

A Go phase server uses the `ai` package of prompt-sdk instead of setting these headers by hand:
`ai.NewClientFromEnv` reads `AI_ENABLED`, `SERVER_AI_HOST` and the service's `AI_SERVICE_KEY`, and
its client sends completions, posts oversight events and checks the AI server's health. The AI
server reads the header names, the label and key rules and the event request from the same
package, so the two sides cannot drift.

| Route | Roles | Purpose |
| --- | --- | --- |
| `POST /v1/chat/completions` | Phase service key, then PromptAdmin, CourseLecturer, CourseEditor | Streamed or plain completion |
| `GET /v1/models` | Phase service key, then PromptAdmin, CourseLecturer, CourseEditor | Models both allowed and available to the key sent along |
| `POST /calls/:callID/events` | Phase service key, then PromptAdmin, CourseLecturer, CourseEditor | Oversight events, on the caller's own calls made by the same service (any call of that service for PromptAdmin) |
| `GET /calls`, `GET /calls/:callID` | PromptAdmin | Audit metadata, and one call's content |

The gateway forwards the body unchanged, except that the `model` must be in `AI_ALLOWED_MODELS`,
`user` is removed so no identifier reaches the provider, and streams always end with a usage
chunk. Only the phase's key goes to the provider, never the caller's token or the `X-Prompt-*`
headers. A call without a service key answers `401` and is not recorded. A call without a Logos key,
without a registered feature of the phase's type and the calling service, or with a feature, template or template version
that is not a label of letters, digits, `.`, `_` and `-` of at most 128 characters answers `400`
and is recorded as denied, without the refused label. If the call cannot be recorded, the
answer is `503` and the provider is never called. Requests over 4 MiB are refused (2 MiB on every
other route); a call ends after 10 minutes, and a streamed call also after 2 minutes without a
chunk.

Oversight events need the service key like inference: the phase server knows what its UI showed,
accepted, edited or rejected, and reports it with the staff member's token. A token alone cannot
write oversight evidence, and an event is only accepted with the key of the service that made the
call, so another phase's key gets the same `404` as another phase's id.

`X-Prompt-Subjects` takes at most 100 course participation ids. They are recorded as given, so the
calling service is responsible for naming the right students.

A feature is named `<phase type slug>.<feature>`, for example `assessment.action_item_suggestions`.
The slug is the phase type name in kebab case. A new feature, or a different retention, is a change
to `servers/ai/feature/registry.go`.

| Feature | Content retention | High-risk |
| --- | --- | --- |
| `assessment.*` | 730 days | yes |

### Action Item Suggestions

`assessment.action_item_suggestions` condenses the self and peer feedback items about one student
into action item suggestions once the assessment is complete. Tutor feedback items rate the tutor,
not the student, so they are left out. Before the prompt is built, the assessment server replaces
every direct identifier in the feedback with `[the student]` or `[another person]`, from a
directory it loads on the caller's behalf: the participants of the phase and of the phase that
provides its teams, every team member and tutor with the tutors' logins, and the course's lecturers
and editors. If any of these sources does not answer, the request fails with `502` and nothing
reaches the AI server.

A course editor may read neither the tutors' logins nor the course staff, and only sees the teams
they lead. The directory therefore comes from routes that answer the caller's token only together
with a service key the assessment server alone holds (`REDACTION_DIRECTORY_KEYS`, checked with
prompt-sdk `serviceAuth` like `AI_SERVICE_KEYS`), so the data reaches the assessment server on
behalf of an editor and is never returned to the editor:

| Route | Returns |
| --- | --- |
| Team Allocation and Self Team Allocation: `GET /course_phase/:coursePhaseID/team/redaction-directory` | Every team with its members and tutors, and every tutor's login, without tutor scoping |
| Core: `GET /api/course_phases/:uuid/redaction-directory` | The lecturers and editors of the phase's course with names, emails and logins |

Both need the role PromptAdmin, CourseLecturer or CourseEditor for the phase on top of the key,
and lecturers and admins get their directory the same way. A course editor stays confined to the
students of the teams they lead: the team scope refuses any other student with `403` before
anything is loaded.

## Audit Records

| Table | Contents | Retention |
| --- | --- | --- |
| `ai_call` | Who (Keycloak `sub` and role, no name), the token's issuer, the calling service, phase, feature, template, requested and served model, system fingerprint, parameters, outcome, status, finish reason, tokens, timings | `AI_AUDIT_METADATA_RETENTION_DAYS` (default 1825) |
| `ai_call_content` | Request and response as passed through, AES-GCM encrypted with a key version byte and bound to the call id; a cancelled stream keeps its partial response | per feature |
| `ai_call_subject` | The course participations named in `X-Prompt-Subjects` | per feature |
| `ai_call_content_restriction` | Content kept but restricted after an erasure request | per feature |
| `ai_call_event` | `shown`, `accepted`, `edited`, `rejected`, `content_viewed` | metadata retention |

Triggers keep the audit tables append-only: the only update completes a pending call once. A daily
purge, which also runs at startup, deletes content and subjects per feature and then metadata, and
closes calls left pending by a restart. The AI server refuses to start unless the metadata
retention is longer than the longest content retention.

## Privacy

- **Export:** the calls a person made, and the calls they were a subject of, with their events and
  the answer of every choice (content, refusal and tool calls).
  Content is included only while it is retained and not restricted, and only to the call's sole
  subject: content that also concerns other people is withheld (GDPR Art. 15(4)). The other
  party's identity is left out.
- **Erasure:** applies to the calls the person was a subject of. High-risk content is restricted
  until its retention ends, other content and the person's subject link are deleted at once. The
  metadata of calls the person made stays as logging evidence.
- **Phase and course deletion:** nothing to delete in the AI server; the audit records stay until
  their retention ends. The phase server deletes its key with the phase.

Core asks the AI server like a phase module in the privacy fan-outs: if it is unreachable, the
privacy request reports the AI part as failed.

## Configuration

| Variable | Purpose |
| --- | --- |
| `AI_ENABLED` | The switch. The Makefile and the deployment derive `COMPOSE_PROFILES=ai` from it |
| `AI_PROVIDER_BASE_URL` | OpenAI-compatible base URL of Logos, including `/v1` |
| `AI_ALLOWED_MODELS` | Comma-separated models Logos hosts locally |
| `AI_ENCRYPTION_KEYS` | Keys for the stored content as `1:<key>,2:<key>`, each `openssl rand -base64 32`. New content uses the highest version |
| `AI_AUDIT_METADATA_RETENTION_DAYS` | Call metadata retention in days |
| `AI_SERVICE_KEYS` | Phase services allowed to call the model, `service1:key1,service2:key2` like `AUDIT_INGEST_KEYS` |
| `AI_SERVICE_KEY_ASSESSMENT` | The assessment server's key in `AI_SERVICE_KEYS`, passed to it as `AI_SERVICE_KEY` |
| `ASSESSMENT_AI_MODEL` | The model the assessment's AI features request, one of `AI_ALLOWED_MODELS` |
| `REDACTION_DIRECTORY_KEYS` | Services allowed to read the redaction directory routes of core, Team Allocation and Self Team Allocation, in the format of `AI_SERVICE_KEYS`: `assessment:<key>` |
| `REDACTION_DIRECTORY_KEY_ASSESSMENT` | The assessment server's key in `REDACTION_DIRECTORY_KEYS`, passed to it as `REDACTION_DIRECTORY_KEY`. Without it the assessment server offers no AI feature |
| `ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS` | Keys the assessment server seals the Logos keys of its phases with, in the format of `AI_ENCRYPTION_KEYS`. Required with `AI_ENABLED=true`, which also adds the key routes and the settings card |
| `AI_HOST` | Where the core client and the AI client reach the AI server; the core host in production |
| `DB_HOST_AI`, `DB_PORT_AI` | The service's own database (local default port 5442) |

Provision `AI_SERVICE_KEYS` like the audit ingest keys: one key per calling service, each generated
with `openssl rand -hex 32` and never the same as that service's audit ingest key. The service name
is the slug its features start with (`assessment`), so a key only reaches its own phase type. To
rotate a key, list the new one next to the old one, switch the service over, then drop the old one.
`REDACTION_DIRECTORY_KEYS` holds one more key of that kind for the assessment server, never the
same as its other keys. In production both variables are secrets of the deployment environment: a
secret missing there renders as an empty variable without an error, and the assessment config then
reports `aiAvailable: false`.

To rotate the content key, add a new version to `AI_ENCRYPTION_KEYS` (for example `1:<old>,2:<new>`)
and redeploy. Every ciphertext starts with its key version, so new content is sealed with version 2
and older rows still open with version 1. Keep a version listed until the retention purge has
removed every row sealed with it; content whose version is missing shows as unavailable.

In production Traefik routes `/ai/api` to the AI server with the API rate limit and without the
compress middleware, which would buffer streamed completions, and `/ai` to the AI client. Locally,
set `AI_ENABLED=true`, `AI_ALLOWED_MODELS` and an `AI_SERVICE_KEYS` entry for every calling phase
in `.env` (without one, every inference call answers `401`): `make db` then starts the AI database,
`make server-ai` the server on port 8092 and `make client-ai` the AI client on port 3013. For the
assessment's AI features, also set `AI_SERVICE_KEY_ASSESSMENT` to the key its `assessment:<key>`
entry names, `REDACTION_DIRECTORY_KEYS` and `REDACTION_DIRECTORY_KEY_ASSESSMENT` the same way, and
`ASSESSMENT_AI_MODEL` to a model in `AI_ALLOWED_MODELS`, then enter the phase's Logos key in the
phase's Settings. Logos answers only from the TUM network or through eduVPN. The e2e
shard `ai` runs the stack with the AI server, the AI client and aimock as the provider.

## Open Items

- A data protection impact assessment (GDPR Art. 35).
- With the data protection officer (#2290): what happens to AI data while `AI_ENABLED=false` (the
  database is stopped, so no purge, export or erasure reaches it); how GDPR erasure weighs against
  the AI Act's logging duties; restricting instead of deleting high-risk content during its
  retention; a pseudonymized study export, only if the aggregate is not enough.
- Follow-ups: prompt-mcp (#2285), the AI chat (#2286), a shared key for configuration tasks
  (#2289), the role model and per-request role lookups (#2288), and the assessment key pilot
  (#2291).
