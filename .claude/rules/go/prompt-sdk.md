---
paths:
  - "servers/**/*.go"
---

# prompt-sdk API Catalog

Go SDK shared across all microservices (source: `github.com/prompt-edu/prompt-sdk`). Always prefer
these over custom implementations.

```go
import promptSDK "github.com/prompt-edu/prompt-sdk"
import "github.com/prompt-edu/prompt-sdk/promptTypes"
import sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
```

## Service startup

- `Bootstrap(ServiceOptions) error`: **phase services start through this**; sets up logging
  and tracing, runs migrations, opens the traced pgx pool, gin with tracing + CORS + audit, the `/api` and
  `/course_phase/:coursePhaseID` groups, `InitPhaseKeycloak`, the `/info` endpoint, and graceful
  shutdown. `main.go` passes `ServiceName`, `BasePath`, `DBEnvPrefix`, `DefaultDBPort`,
  `DefaultAddress`, `Capabilities` (audit is added) and a
  `RegisterRoutes(api, coursePhase, conn)` callback. Never hand-roll this sequence.
- `sdkUtils.GetDatabaseURLForPrefix(envPrefix, defaultPort)`: per-phase `DB_HOST_<PREFIX>` /
  `DB_PORT_<PREFIX>` URL; `sdkUtils.GetDatabaseURL()` for the generic `DB_HOST` / `DB_PORT` (core).
- `sdkUtils.SanitizeDatabaseURL(input)`: masks the password of any PostgreSQL URL before logging.

## Middleware & Auth

- `InitPhaseKeycloak() error`: reads `KEYCLOAK_HOST`, `KEYCLOAK_REALM_NAME`, and
  `SERVER_CORE_HOST` and calls `InitAuthenticationMiddleware`. `Bootstrap` calls it; a service
  with its own startup sequence calls it directly. Never hand-roll an `initKeycloak()`.
- `InitAuthenticationMiddleware(KeycloakURL, Realm, CoreURL string) error` — call once in `main.go`.
- `AuthenticationMiddleware(allowedRoles ...string) gin.HandlerFunc` — route protection factory.
- `CORSMiddleware(clientHost string) gin.HandlerFunc`.
- `GetTokenUser(c *gin.Context) (TokenUser, bool)` — `ID`, `Email`, `Roles`, `IsStudentOfCourse`,
  `CourseParticipationID`, …
- Role constants: `PromptAdmin`, `PromptLecturer`, `CourseLecturer`, `CourseEditor`, `CourseStudent`.

## Data fetching (inter-service)

- `FetchJSON(ctx context.Context, url, authHeader string) ([]byte, error)`
- `sdkUtils.SendCoreRequest(ctx context.Context, method, authHeader string, body io.Reader, url string)` — raw
  request against core when `FetchJSON` is not enough; pair with `sdkUtils.GetCoreUrl()`
- `FetchAndMergeParticipationsWithResolutions(ctx, coreURL, authHeader, coursePhaseID)`
- `FetchAndMergeCourseParticipationWithResolution(ctx, coreURL, authHeader, coursePhaseID, courseParticipationID)`
- `FetchAndMergeCoursePhaseWithResolution(ctx, coreURL, authHeader, coursePhaseID)`
- `ResolveParticipation`, `ResolveCoursePhaseData`, `ResolveAllParticipations` (all take `ctx` first)

## AI server (`ai` subpackage)

The contract between a phase service and the AI server (`servers/ai`). Never set the `X-Prompt-*`
headers or post AI events by hand.

- `ai.NewClientFromEnv(serviceName) *ai.Client`: from `AI_ENABLED`, `SERVER_AI_HOST` and
  `AI_SERVICE_KEY`; nil while AI is off or misconfigured, so hide every AI surface on nil and while
  `client.Healthy(ctx)` is false
- `ai.Call{ProviderKey, Feature, Template, TemplateVersion, Subjects}`: the phase's Logos key, the
  feature as `<service>.<feature>`, and the course participations the call is about
- `client.ChatCompletion(ctx, coursePhaseID, authHeader, call, body)`: the answer comes back unread
  for a stream pass-through; `ai.CallID(response.Header)` names the recorded call
- `client.PostEvent(ctx, coursePhaseID, callID, authHeader, ai.EventRequest{...})`: `shown`,
  `accepted`, `edited` (needs `EditDistance`), `rejected`, with `TargetID`
- `client.Transport` and `client.BaseURL` for a stock OpenAI client, `client.SetHeaders` for an
  `httputil.ReverseProxy`. The AI server reads the same header constants, `ai.ValidLabel`,
  `ai.ValidProviderKey` and `ai.MaxSubjects`

## Utilities

- `GetEnv(key, defaultValue string) string`
- `DeferDBRollback(tx pgx.Tx, ctx context.Context)`
- `sdkUtils.GetCoreUrl() string` — core base URL from `SERVER_CORE_HOST`
- `sdkUtils.RunMigrations(databaseURL, migrationPath string) error` — startup migrations
- `sdkUtils.HandleError(c *gin.Context, statusCode int, err error)`: writes the shared
  `sdkUtils.ErrorResponse` body and hands the error to the request log line, which logs a 5xx as
  an error. Do not log the same error again

## Tracing (`tracing` subpackage)

`Bootstrap` traces requests and queries on its own. A call to another service is traced when it goes
through the SDK helpers or `tracing.NewHTTPClient`. See
`docs/contributor/guide/tracing.md`.

- `tracing.Start(ctx, name) (context.Context, trace.Span)`: a span around your own logic
- `tracing.NewHTTPClient(timeout) *http.Client`: every call to another service uses this, with
  `http.NewRequestWithContext`
- `tracing.Detach(ctx) context.Context`: the context for a goroutine that outlives the request
- Services without `Bootstrap` (core, ai, infrastructure_setup): `promptSDK.InitTelemetry(name)`,
  `tracing.NewPool(ctx, url)`, `router.Use(tracing.Middleware(name)...)`
- `FetchJSON`, the `Resolve*` / `FetchAndMerge*` functions and the `keycloakCoreRequests` calls
  take the request context as their first argument

## Test helpers (`testutils` subpackage)

Import as `sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"`. Never fork these into a
service-local `testutils` package.

- `SetupTestDBWithMigrations(ctx, migrationsDir, queryFactory, seedPaths...)`: testcontainers
  Postgres built from the service's real migrations, then loaded with data-only seeds:
  `sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/x.sql")`.
  Seeds in `database_dumps/` hold data only (`INSERT`, or an `UPDATE` that pins a row a migration
  creates), never DDL.
- `SetupTestDB(ctx, sqlDumpPath, queryFactory)` loads one file with schema and data. Use it only for
  tests that apply a migration by hand on top of an older schema (e.g. `timeframe/migration_test.go`).
- `MockPermissionMiddleware(authRoles ...string) gin.HandlerFunc`, `MockAuthMiddleware(...)`

## Validation (`utils` subpackage)

- `RegisterValidation(tag, fn)`, `ValidateStruct(s)`
- Built-in validators: `matriculationNumber` (8 digits starting with `0`), `universityLogin`
  (TUM ID format `aa00aaa`).

## Types (`promptTypes` subpackage)

- Domain: `Person`, `Student`, `Team`, `MetaData`, `CoursePhaseParticipationWithStudent`
- Application answers: `AnswersText`, `AnswersMultiSelect`, `ReadApplicationAnswersFromMetaData(data)`
- Phase management: `PhaseCopyRequest`, `PhaseCopyHandler`, `PhaseConfigHandler`
- Endpoint registration: `RegisterCopyEndpoint(...)`, `RegisterConfigEndpoint(...)`
- Enums: `Gender` (`male`|`female`|`diverse`|`prefer_not_to_say`), `StudyDegree` (`bachelor`|`master`)
