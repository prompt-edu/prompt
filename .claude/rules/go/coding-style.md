---
paths:
  - "servers/**/*.go"
---

# Go Coding Style

Stack: Go 1.26, Gin, PostgreSQL (pgx), sqlc, golang-migrate. Extends `../common/coding-style.md`.
For deeper idioms (concurrency, errgroup, context, anti-patterns) use the `golang-patterns` skill.

## Formatting & design

- `gofmt` and `goimports` are mandatory — no style debates.
- Accept interfaces, return concrete types (structs). Keep interfaces small (1–3 methods) and
  defined on the consumer side.

## Naming

- **PascalCase:** exported types/functions (e.g. `CourseService`, `CreateCourse`).
- **camelCase:** unexported functions, local variables.
- **snake_case:** database columns and tables.

## Module structure

```text
module/
  moduleDTO/        # request/response DTOs
  router.go         # Gin routes, auth middleware
  service.go        # business logic
  service_test.go   # tests
  validation.go     # input validation
```

## Error handling

```go
func handler(c *gin.Context) {
    id, err := uuid.Parse(c.Param("id"))
    if err != nil {
        sdkUtils.HandleError(c, http.StatusBadRequest, err)
        return
    }
    // ... business logic
}
```

Wrap errors with context as they propagate, using `%w` so callers can `errors.Is`/`errors.As`:

```go
if err != nil {
    return fmt.Errorf("failed to fetch tutors for phase %s: %w", coursePhaseID, err)
}
```

## Logging

```go
import log "github.com/sirupsen/logrus"
log.Debug(...) ; log.Info(...) ; log.Warn(...) ; log.Error("...: ", err)
```

Logs are JSON, one line per request comes from the SDK (`docs/contributor/guide/logging.md`):

1. A 5xx is logged exactly once, as an error. `sdkUtils.HandleError` does that: do not add a
   `log.Error` next to it, and do not answer a 5xx without it.
2. A 4xx is info or warn, never error.
3. A background job logs its start, its end and its failure with the ID of the job.
4. A failed call to another service or an external system logs the target and the status.
5. No names, e-mail addresses or matriculation numbers. Log IDs.
6. One layer logs an error. The layers above wrap it with `%w` and return it.

## Environment variables

```go
dbHost := utils.GetEnv("DB_HOST", "localhost")
```

Critical: `DB_*` (per-service), `KEYCLOAK_*`, `CORE_HOST` (CORS), `SERVER_CORE_HOST` (inter-service), `DEBUG`.
