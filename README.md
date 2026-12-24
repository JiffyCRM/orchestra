# orchestra

Single backend entry point for browser traffic (see `orchestra-service-plan.md`).

**v1 (strangler slice):** screen-level read RPCs shaped by the UI pages, not 1:1 domain
mirrors — `GetBootstrap` (profile + organizations + optional permissions, concurrent) and
`GetOrganizationMembers` / `GetOrganizationRoles` / `GetOrganizationPermissions` /
`GetOrganizationEntities` (membership gate, concurrent fan-out, batched capability checks,
bounded parallel profile enrichment), plus the `GetUserProfile` / `ListMyOrganizations`
reads the BFF still uses directly. Record CRUD (`GetOrganizationRecords`, `CreateRecord`,
`GetRecord`, `UpdateRecord`, `DeleteRecord`, `ListFilterableFields`), profile mutations
(`UpsertUserProfile`, `DeleteUserProfile`), and identity provider listing (`ListProviders`)
are also pass-throughs behind the org gate. Workflows (`EnsureUser`, `CreateOrganizationWithDefaults`)
run sequential legs. No storage, no business logic, no audit writes; downstream
services keep validation, permissions, and audit. The UI enables this path only when
`ORCHESTRA_ADDR` is set; unset, it keeps calling domain services directly.

## Run

```sh
make test
make run   # USER_ADDR=localhost:50053 MEMBERSHIP_ADDR=localhost:50052 ENTITY_ADDR=localhost:50054 IDENTITY_LINK_ADDR=localhost:50051 RECORD_ADDR=localhost:50055 (port 50061)
```

Env: `GRPC_PORT` (50061), `LOG_LEVEL` (info), `USER_ADDR` (required),
`MEMBERSHIP_ADDR` (required), `ENTITY_ADDR` (required), `IDENTITY_LINK_ADDR` (required),
`RECORD_ADDR` (required), `DOWNSTREAM_TIMEOUT` (4s).

## System logging (slog, not audit)

Local structured logs only — never mixed with the business audit `log` service,
which Orchestra does not call. `LOG_LEVEL=trace|debug|info|warn|error` (default
`info`): trace = each downstream movement starts + passing health checks,
debug = movement completed/rejected with duration, info = successful request,
warn = caller-caused codes, error = operational failures and panics. Every line
carries `"service":"orchestra"`. Under Compose (`make up-backend`), set
`ORCHESTRA_LOG_LEVEL=trace` to raise verbosity without editing the file.

## Layout (orchestration, not a domain service)

- `internal/orchestration/` — one file per movement (`get_user_profile.go`,
  `list_my_organizations.go`, `get_bootstrap.go`, `get_organization_members.go`,
  `get_organization_roles.go`, `get_organization_permissions.go`,
  `get_organization_entities.go`, `get_organization_records.go`, `create_record.go`,
  `get_record.go`, `update_record.go`, `delete_record.go`, `list_filterable_fields.go`,
  `ensure_user.go`, `create_organization_with_defaults.go`, `upsert_user_profile.go`,
  `delete_user_profile.go`, `list_providers.go`), plus `gate.go` (org gate),
  `profiles.go` (bounded batch), `service.go` (composition),
  `downstream.go` (ports), `parallel.go` (WaitGroup fan-out), `mappers.go`,
  `movement_log.go`
- `internal/auth/` — caller identity (`context.go`) and its interceptor
- `internal/clients/` — warm connections (`clients.go`) and health (`health.go`)
- `internal/server/` — server composition (`grpc.go`), interceptors, health loop
- `internal/loglevel/` — level parsing (`trace`…`error`), code→level mapping, logger
- `internal/testutil/` — shared test log collector (test-only)

Proto sources live in `api/proto/` (`orchestra/v1` is ours; `user/v1` and
`membership/v1` and `entity/v1` and `identity/v1` and `record/v1` are vendored copies with `go_package` rewritten to this module —
re-copy from the domain repos when they change, then `make generate`).
