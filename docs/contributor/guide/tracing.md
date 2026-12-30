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
  child span, and the called service continues the same trace (see rule 2 below). In production,
  calls from core to a phase server are the exception: they go through the public proxy, which
  [removes the trace headers](/admin/tracing#requests-from-outside)
- a request that ends with a 5xx is marked as failed and carries the error that the handler passed to
  `sdkUtils.HandleError`
- spans carry the user ID, the roles and the course phase ID, never names or e-mail addresses

`/info`, `/hello`, `/health` and CORS preflights are not traced.

## Use traces locally

Tracing is on in local development. You need no account and no extra setup.

1. **Start the stack.** `make db` starts Jaeger together with the databases and Keycloak. Start
   the servers with `make servers` (or one with `make server-<name>`).
2. **Make a request.** Click through the client or call the API. Every traced request leaves a
   trace within a few seconds.
3. **Open Jaeger** at [http://127.0.0.1:16686](http://127.0.0.1:16686). In a worktree, `make stack`
   prints the Jaeger address of its stack.

Servers that run in Docker (`docker compose up`) send their traces to the same Jaeger. In a
worktree, run the servers with `make servers` instead: a plain `docker compose up` there uses
another Compose project, and its servers do not reach the Jaeger of the worktree's stack.

### Find the trace of one request

You rarely browse traces. You start from a request and want its trace. Locally every request is
recorded, so each of these three ways works. A deployment that records only a share of the
requests (see the [admin guide](/admin/tracing)) has a trace only for that share.

- **From the browser.** Every response to a traced request carries its trace ID in the
  `X-Trace-Id` header. Copy it from the network tab into the search field at the top of Jaeger.
- **From a log line.** The request line of every server has a `trace_id` field, and so does the
  line of a failed request, see [Logging](logging.md). Search Jaeger for that ID.
- **From Jaeger's search.** Pick a **Service**, optionally an **Operation** (the route, for example
  `GET /assessment/api/course_phase/:coursePhaseID/config`), and press **Find Traces**.

The **Tags** field of the search narrows the result. Useful tags:

| Tag | Finds |
| --- | --- |
| `error=true` | requests that failed with a 5xx |
| `http.response.status_code=403` | requests with this status |
| `user.id=<uuid>` | everything one user did |
| `prompt.course_phase.id=<uuid>` | everything in one course phase |

**Min Duration** (for example `200ms`) finds slow requests.

### Read a trace

A trace is a tree of spans. Time runs from left to right, and a child span is a step inside its
parent.

| Span | What it is |
| --- | --- |
| `GET /assessment/api/course_phase/:coursePhaseID/config` | a request a server handled, named after its route |
| `GET` with a `url.full` tag | a call this server made to another service |
| `SELECT`, `INSERT`, `UPDATE`, `DELETE` | a database query. The `db.query.text` tag holds the SQL, and its first line is the name of the sqlc query |
| a name in plain words, such as `copy phase configurations` | a span somebody added by hand, see below |

Each service has its own color. A request that crosses services shows as one trace: the span of
the outgoing call in the first service is the parent of the request span in the second.

A red span failed. Click it: the tags and the **Logs** section show the error that the handler
passed to `sdkUtils.HandleError`. A handler that answers a 5xx with `c.JSON` leaves a red span
without the error text; its cause is then in the server log under the same `trace_id`. The span of the call that received a 4xx or 5xx is red as well,
so you can follow the red spans down to the service where the error started.

### What traces are good for

- **"Why does this request return a 500?"** Take the `X-Trace-Id` of the response, open the trace
  and follow the red spans. The error text is on the deepest one. If that span has none, search the
  server log for the `trace_id`.
- **"Why is this page slow?"** Open the trace of the slow request and look for the widest span.
  Many short query spans of the same kind in a row are a query in a loop.
- **"Which services does this feature touch?"** One trace shows every service and every query of
  the request.
- **"Did my change add queries?"** Compare the number of spans of the same request before and
  after. Jaeger shows the count in the trace list, and **Compare** puts two traces side by side.

### When a trace is missing or broken

| What you see | Likely cause |
| --- | --- |
| No trace at all | Jaeger is not running (`make db`), or `OTEL_EXPORTER_OTLP_ENDPOINT` is empty in `.env.dev`. With an empty endpoint the responses carry no `X-Trace-Id` either. Restart the server after you change it. |
| The response has no `X-Trace-Id` | The route is `/info`, `/hello` or `/health`, or the request is a CORS preflight. |
| The called service shows up as a trace of its own | The call did not use `tracing.NewHTTPClient`, or it did not get the request's context. See rule 2 below. In production it is expected for calls from core to a phase server, because the public proxy removes the trace headers. |
| Queries show up as traces of their own | The code passed `context.Background()` instead of the request's context. See rule 1 below. |
| Work in a goroutine is missing | The goroutine used the request's context after the handler returned. See rule 3 below. |

### Turn it off

Set `OTEL_EXPORTER_OTLP_ENDPOINT=` (empty) in `.env.dev` and restart the servers. This covers the
servers that `make` starts on the host. If your shell sets `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, unset
it as well: tracing is off only when both are empty. Servers in Docker get `http://jaeger:4318` from
`docker-compose.yml`; without the `jaeger` container they export to nowhere, which is harmless.
Tests do not need Jaeger.

## Three rules that keep a trace in one piece

**1. Pass a context on.** The gin context works directly, and so does everything derived from it:

```go
func (s *Service) list(c *gin.Context) {
    teams, err := s.queries.GetTeams(c, coursePhaseID)                 // traced
    teams, err := s.queries.GetTeams(c.Request.Context(), coursePhaseID) // traced
    teams, err := s.queries.GetTeams(context.Background(), coursePhaseID) // NOT in the trace
}
```

Both forms land in the trace. Only `c.Request.Context()` also stops the query when the client
leaves; `c` itself is never canceled.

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
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Where traces go, for example `http://jaeger:4318`. Tracing is off when this and `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` are both empty or unset. |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | How much is recorded. Unset records every request. |
| `TRACE_RETENTION` | How long Jaeger keeps a trace, default `168h`. |

Production setup: [Tracing (admin guide)](/admin/tracing).
