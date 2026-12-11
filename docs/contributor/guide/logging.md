---
title: Logging
sidebar_position: 82
---

# Logging (developer guide)

Servers log with [logrus](https://github.com/sirupsen/logrus) to stdout, one JSON object per
line. `LOG_FORMAT=text` switches to readable text; the env templates set it for local
development. Every line carries the `service` name.

## The request line

The SDK writes one line per request. You do not log requests yourself.

```json
{"level":"info","msg":"request handled","service":"assessment","method":"GET",
 "route":"/assessment/api/course_phase/:coursePhaseID/config","course_phase_id":"3f2a...",
 "status":200,"duration_ms":12,"user_id":"9b1c...","trace_id":"4bf92f3577b34da6a3ce929d0e0e4736"}
```

The line has the route, not the path, because a path can contain free text such as a search term.

A request that fails with a 5xx is logged as an error with the message `request failed` and the
error that the handler passed to `sdkUtils.HandleError`. A 4xx is logged as info. The `trace_id`
leads to the trace in Jaeger, see [Tracing](tracing.md).

## Rules

1. **A 5xx is logged exactly once, as an error.** `sdkUtils.HandleError` takes care of it. Do not
   put a `log.Error` next to it, and do not answer a 5xx without it.
2. **A 4xx is info or warn, never error.** A wrong request is not a fault of the server.
3. **A background job logs its start, its end and its failure,** each with the ID of the job.
4. **A failed call to another service or an external system logs the target and the status.**
5. **No names, e-mail addresses or matriculation numbers.** Log IDs.
6. **One layer logs an error.** The layers above wrap it with `%w` and return it.

```go
// Good: the service wraps, the handler reports once.
func (s *Service) load(ctx context.Context, id uuid.UUID) (Team, error) {
    team, err := s.queries.GetTeam(ctx, id)
    if err != nil {
        return Team{}, fmt.Errorf("load team %s: %w", id, err)
    }
    return team, nil
}

func (s *Service) get(c *gin.Context) {
    team, err := s.load(c, id)
    if err != nil {
        sdkUtils.HandleError(c, http.StatusInternalServerError, err)
        return
    }
    c.JSON(http.StatusOK, team)
}
```

Use fields for values you want to search for:

```go
log.WithField("export_id", exportID).Info("privacy export started")
```
