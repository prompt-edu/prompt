---
title: Tracing
sidebar_position: 81
---

# Tracing (developer guide)

A trace shows one request on its way through PROMPT: which services it touched, which database
queries ran, how long each step took and where it failed. Every server sends its traces to
[Jaeger](https://www.jaegertracing.io/). The `tracing` package of `prompt-sdk` does the work.

## You get this without writing code

A service that starts through `promptSDK.Bootstrap` is traced completely:

- every request is a span, named after its route
- every database query is a child span (the SQL text, never the arguments)
- every call to another PROMPT service through the SDK helpers or `tracing.NewHTTPClient` is a
  child span, and the called service continues the same trace (see rule 2 below)
- a request that ends with a 5xx is marked as failed and carries the error
- spans carry the user ID, the roles and the course phase ID, never names or e-mail addresses

`/info`, `/hello`, `/health` and CORS preflights are not traced.

## Look at a trace

`make db` starts Jaeger together with the databases. Open [http://127.0.0.1:16686](http://127.0.0.1:16686), pick a
service and press **Find Traces**. In a worktree, `make stack` prints the Jaeger address of its
stack.

Every response to a traced request carries its trace ID in the `X-Trace-Id` header. To find the trace of one request,
copy the header from the browser's network tab into the search field at the top of Jaeger. The
same ID is the `trace_id` field of the request's log line, see [Logging](logging.md).

To turn tracing off locally, set `OTEL_EXPORTER_OTLP_ENDPOINT=` (empty) in `.env.dev`.

## Three rules that keep a trace in one piece

**1. Pass a context on.** The gin context works directly, and so does everything derived from it:

```go
func (s *Service) list(c *gin.Context) {
    teams, err := s.queries.GetTeams(c, coursePhaseID)                 // traced
    teams, err := s.queries.GetTeams(c.Request.Context(), coursePhaseID) // traced
    teams, err := s.queries.GetTeams(context.Background(), coursePhaseID) // NOT in the trace
}
```

**2. Call other services with the traced client and the request's context.**

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
resp, err := tracing.NewHTTPClient(10 * time.Second).Do(req)
```

`promptSDK.FetchJSON(ctx, url, authHeader)` and the resolution helpers already do this. Do not use
`http.Get`, `http.DefaultClient` or a bare `&http.Client{}`: the call still works, but the called
service starts a new trace.

**3. Detach before you start a goroutine.** A request's context is cancelled, and its gin context
is reused, as soon as the handler returns. Work that outlives the request takes a detached context:

```go
background := tracing.Detach(c) // keeps the trace, drops the cancellation
go func() {
    s.runExport(background, exportID)
}()
```

## Add your own span

The automatic spans tell you which queries and calls ran. Add a span when a piece of your own
logic is worth seeing as one block: a matching run, a batch of e-mails, a copy across services.

```go
func (s *CourseCopyService) copyPhaseConfigurations(c *gin.Context, phaseIDMap map[uuid.UUID]uuid.UUID) error {
    ctx, span := tracing.Start(c, "copy phase configurations")
    defer span.End()

    for oldPhaseID, newPhaseID := range phaseIDMap {
        // Use ctx from here on: everything below shows up inside the new span.
        oldPhase, err := s.coursePhases.GetCoursePhaseByID(ctx, oldPhaseID)
        // ...
    }
}
```

Working examples in the code:

| Span | Where |
| --- | --- |
| `copy phase configurations` | `servers/core/course/copy/copy_phases.go` |
| `delete user data in core` | `servers/core/privacy/service/deletion_executeCoreDeletion.go` |
| `send evaluation reminders` | `servers/assessment/coursePhaseConfig/evaluationReminderSend.go` |

Name a span after what it does, in lower case, without IDs. To attach an ID, set an attribute:
`span.SetAttributes(attribute.String("prompt.team.id", teamID.String()))`. Never put names,
e-mail addresses or matriculation numbers on a span.

Do not add a span per function. A span that only wraps one query or one HTTP call repeats what
is already there.

## Services without `Bootstrap`

Core, AI and infrastructure_setup build their router themselves and wire the same pieces by hand:

```go
defer promptSDK.InitTelemetry("core")() // logging and tracing, flushes on exit

conn, err := tracing.NewPool(ctx, databaseURL) // pgx pool with query spans

router := gin.New()
router.Use(tracing.Middleware("core")...) // request span, request log line, panic recovery
```

## Configuration

| Variable | Meaning |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Where traces go, for example `http://jaeger:4318`. Empty or unset: tracing is off. |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | How much is recorded. Unset records every request. |
| `TRACE_RETENTION` | How long Jaeger keeps a trace, default `168h`. |

Production setup: [Tracing (admin guide)](/admin/tracing).
