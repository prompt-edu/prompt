# Testing (all code)

- Run `make lint` and `make test` before considering a change done. `make lint` type-checks every
  client workspace too (`make typecheck-clients` alone); core's check covers the remote code it
  imports, so a change in one component can fail core's check.
- **Clients:** Vitest at the `clients/` workspace root (`make test-clients`, or `yarn test` from
  `clients/`; `yarn vitest run <workspace>` for one workspace). Tests are colocated as
  `*.test.ts(x)` next to the module they cover, run in a `node` environment, and import
  `describe`/`it`/`expect` from `vitest` explicitly. Keep them on pure modules: anything needing a
  browser belongs in the Playwright suite.
- **Go:** `cd servers/<service> && go test ./...`. Tests use `testcontainers-go` for DB isolation
  via `sdkTestUtils.SetupTestDBWithMigrations()`, which applies the service's `db/migration` and then
  data-only seeds from `database_dumps/*.sql` (DML only, never DDL); pattern `*_test.go`.
- **End-to-end:** Playwright, in `e2e/`, one shard at a time. Run `make test-e2e-shard SHARD=<name>`
  (with no argument it prints the available shards), or `make test-e2e-shard PATHS="<pattern>"` for a
  narrower slice. Do **not** run `make test-e2e`: CI never runs the whole suite in one container
  either, it fans `e2e/shards.json` out one shard per service. See `e2e/README.md` for the stack it
  boots and the seeded users, and use the `e2e-testing` skill for Page Object Model, config, and
  flaky-test strategies.
- Add or update tests for behavior you change; don't mark work complete with failing tests.
