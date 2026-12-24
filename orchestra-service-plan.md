# Orchestra service — design plan

## Goal

Introduce a single backend entry point for all browser-originated traffic.

- UI depends only on Orchestra (dependency reduction).
- Orchestra coordinates domain services on a private network.
- Latency is treated as a first-class constraint: thin pass-through for simple ops, concurrent fan-out where calls are independent.
- System/debug logging is local to Orchestra.
- Business audit logging can move to Orchestra for workflows it owns (domain services stop depending on `log` for those paths).

This plan is based on the current wiki service catalog and existing patterns (database-per-service, membership as permission engine, opaque identity, append-only audit log, agent read gateway).

---

## Settled decisions

### Placement

```text
Browser → UI (Next.js BFF) → Orchestra → domain services
```

- UI never calls identity-link, user, membership, entity, record, log, agent, email, etc. directly.
- Orchestra is the only public backend surface for the UI.
- Domain services remain private (Compose/internal network only).

### Responsibilities

**Orchestra owns**
- Pass-through RPCs for single-service operations (minimal logic, lowest added latency).
- Workflow RPCs for multi-service operations (sequence + parallel fan-out).
- Local system/debug logging (request_id, step name, latency, error) — no RPC.
- Optional business audit append to `log` after a successful workflow.
- Workflow-level failure policy (fail-fast vs defined partial success).

**Orchestra does not own**
- Domain validation rules (entity/record/membership keep these).
- Permission catalogue or effective-permission computation (membership keeps these).
- Storage of PII, emails, or display names.
- Cross-database rollback / 2PC.
- Becoming a second rules engine or god-service.

### Latency rules

1. One hop from UI to Orchestra is accepted for dependency clarity.
2. Pass-through handlers must stay thin (auth context in → one downstream call → response out).
3. Independent downstream calls run concurrently (`errgroup` / WaitGroup).
4. Dependent calls stay sequential (output of A is input of B).
5. Warm long-lived gRPC channels from Orchestra to every domain service.
6. Short per-call deadlines; slightly higher overall workflow deadline.
7. Do not force artificial workflows for simple CRUD.

### Consistency / failure rules

- No distributed transactions across service databases.
- Prefer ordered writes + **defined acceptable partial states**.
- Compensation only where partial state is harmful and reversible; not in v1 unless required.
- Downstream permission/validation errors fail the workflow with a clear error.
- Downstream unavailable → fail the workflow (unless an explicit degraded mode is defined later).
- Business audit append is best-effort and only after overall workflow success; log failure must not fail the user action.

### Logging split

| Kind | Owner | Mechanism |
|------|--------|-----------|
| System / debug | Orchestra process | Structured local logs (`request_id`, steps, timings, errors). No RPC to `log`. |
| Business audit | `log` service | Single `AppendLog` after successful workflow (IDs + event type only). |
| Domain services | No longer call `log` for Orchestra-covered workflows | Removes vendored log client dependency on those paths. |

### Permission model

- Domain services continue to enforce their own `CheckPermission` calls (defense in depth).
- Orchestra forwards `x-user-id` (and org scope where required) on every downstream call.
- Orchestra does not become the only security boundary and does not use a privileged “superuser” identity for normal user traffic.

### Agent path

- **Reads:** existing `agent` gateway remains valid (permission + sensitivity aware).
- **Writes (future):** go through Orchestra so workflows, `is_agentic`, and audit stay consistent.
- Orchestra propagates `is_agentic` into the final business audit entry when the caller is an agent-driven workflow.

---

## Non-goals (v1)

- Full saga compensation framework / compensation tables.
- Caching layer inside Orchestra.
- Replacing membership permission engine.
- Moving agent read tools behind Orchestra (optional later).
- Chatty N+1 fan-out APIs (“get contact + all related rows one by one”).
- Claiming cross-service rollback.

---

## Service shape

- **Name:** `orchestra`
- **Runtime:** Go + gRPC (same conventions as existing services)
- **Suggested port:** `50061`
- **Data:** none required in v1 (no dedicated business database). Optional later for workflow idempotency keys only.
- **Deps:** gRPC clients to identity-link, user, membership, entity, record, log (and later agent/email as needed).

### Internal structure

```text
Orchestra
├── Pass-through handlers   // 1:1 domain RPCs, minimal logic
├── Workflow handlers       // multi-call, sequence + parallel
├── System logger           // local structured logs
└── Audit writer            // optional AppendLog after success
```

---

## Phase 0 — Plan freeze

- Freeze this document.
- No code, no wiki page yet.
- Exit: human approval of decisions above.

---

## Phase 1 — Orchestra skeleton + pass-through path

> Status (2026-12-24): skeleton implemented as a strangler slice — see Revision notes. Read-only
> `GetUserProfile` + `ListMyOrganizations` pass-throughs on port 50061; UI routes them via
> Orchestra only when `ORCHESTRA_ADDR` is set (default: direct domain clients, unchanged).

- Create `orchestra` repo following existing Go service layout (discover conventions from entity/record/membership at implementation time).
- Proto `orchestra.v1.OrchestraService` with a small set of **pass-through** RPCs that the UI needs immediately (start from current UI call sites; do not invent a full mirror of every domain RPC on day one).
- Forward `x-user-id` and required org/resource IDs unchanged.
- Local system logging on every request (start, end, latency, error).
- Warm gRPC clients to domain services.
- Tests: happy path proxy, downstream error mapping, missing `x-user-id`.
- Exit: UI can call at least one real read and one real write only through Orchestra; tests pass.
- Wiki step (after tests): add `micro-services/orchestra.md` from verified code; update `ALL_MICRO_SERVICES.md` / index.

**Latency note:** measure p50/p95 for a simple `Get` before/after moving it behind Orchestra.

---

## Phase 2 — First workflows (dependency reduction where it hurts)

Implement only two workflows.

### `EnsureUser`

- **Intent:** identity + profile in one UI call (onboarding / sign-in completion).
- **Flow:**
  1. `identity-link.GetOrCreate` (sequential — produces `internal_id`)
  2. `user.UpsertUser` (sequential — requires `internal_id`)
  3. Optional business `log.Append` after success
- **Partial state:** identity without profile is acceptable; do not compensate/delete identity on profile failure unless product explicitly requires it.
- **Parallelism:** none (true dependency).

### `CreateOrganizationWithDefaults`

- **Intent:** create org and seed default entities as one unit from the UI.
- **Flow:**
  1. `membership.CreateOrganization` (sequential — produces `organization_id`)
  2. `entity.SeedDefaultEntities` / equivalent seed path (sequential — needs `organization_id`)
  3. Single business `log.Append` (“organization created + defaults seeded”) after success
- **Partial state:** org exists without defaults is acceptable for v1; surface failure; optional later repair job.
- **Parallelism:** none (true dependency).

Tests for both: success path, mid-flow downstream failure, permission denied, log-down-still-succeeds, system log contains step timings.

Exit: UI onboarding + create-org use only these Orchestra RPCs; tests pass; wiki updated from code.

---

## Phase 3 — Parallel fan-out where safe

Pick 1–2 real UI pages that currently do multiple independent reads (e.g. bootstrap: profile + orgs + permissions).

- Add a coarse Orchestra RPC that runs independent calls concurrently via `errgroup`.
- Fail-fast on hard errors unless product defines partial response.
- System log per-step timings to prove the win (`max` vs `sum`).
- Exit: measured latency improvement on that page; wiki notes the workflow and parallelism rules.

---

## Phase 4 — Move business audit ownership for Orchestra workflows

- For workflows implemented in Orchestra, domain services **do not** append to `log` on those paths.
- Orchestra performs the single post-success `AppendLog`.
- Keep domain-level appends only for mutations still called outside Orchestra (should shrink over time).
- Tests: exactly one business audit row per successful workflow; none on failure.
- Wiki: update `log.md`, `entity.md`, `record.md`, `membership.md`, `orchestra.md` from verified behavior.

---

## Phase 5 — Expand pass-through coverage + UI cutover

- Inventory remaining UI → domain direct calls.
- Add pass-through RPCs as needed (still thin).
- Remove direct domain clients from UI until UI → Orchestra is the only path.
- Exit: UI has no domain service addresses/protos except Orchestra; smoke test full critical paths.

---

## Phase 6 — Agent write path (when agent writes exist)

- Agent-initiated mutations call Orchestra workflows with `is_agentic=true`.
- Orchestra propagates the flag into business audit entries.
- BYOK invariant unchanged: no model/provider/key identity stored in audit rows.
- Exit: tests prove agent vs human audit distinction; wiki updated.

---

## Phase 7 — Hardening

- Deadline/timeout policy documented and tested.
- Idempotency keys for selected workflows (optional; only if duplicate submits are a real problem).
- Failure-injection: domain service down mid-workflow → clear error, no silent partial success beyond defined policy.
- Coverage checklist: every UI critical path goes through Orchestra; no accidental direct calls.
- Exit: checklist filled; p50/p95 notes recorded for hot RPCs.

---

## Parallelism policy (normative)

```text
Build the dependency graph of downstream calls for the workflow.
- No edge between A and B → run A and B concurrently.
- Edge A → B (B needs output of A) → run sequential.
Never invent temporary IDs to force parallelism.
Prefer fewer coarse RPCs over many parallel tiny ones when payload allows.
```

### Examples

| Workflow | Parallel? |
|----------|-----------|
| EnsureUser | No — identity then profile |
| CreateOrganizationWithDefaults | No — org then seed |
| Dashboard bootstrap (profile + orgs + effective permissions) | Yes — independent reads |
| Get entity definition + list records (entity id known) | Yes |

---

## Proto sketch (illustrative — refine at implementation)

```protobuf
service OrchestraService {
  // Pass-through examples (expand from real UI needs)
  rpc GetUserProfile(GetUserProfileRequest) returns (GetUserProfileResponse);
  rpc ListMyOrganizations(ListMyOrganizationsRequest) returns (ListMyOrganizationsResponse);

  // Workflows
  rpc EnsureUser(EnsureUserRequest) returns (EnsureUserResponse);
  rpc CreateOrganizationWithDefaults(CreateOrganizationWithDefaultsRequest)
      returns (CreateOrganizationWithDefaultsResponse);
}
```

Exact fields must follow existing domain protos and wiki API rules when implemented. Do not invent fields ahead of code.

---

## Wiki / AGENTS.md obligations

- Follow existing AGENTS.md: read wiki first; do not assume; document after code passes tests.
- `orchestra.md` uses the standard service template (Responsibilities, Key Behaviors, API, Security, Dependencies).
- No long prose; lists only; short bullets.
- Update `ALL_MICRO_SERVICES.md` when Orchestra becomes active.

---

## Success criteria

1. UI depends on a single backend service (Orchestra).
2. Multi-service product flows are explicit workflows with clear failure policy.
3. Independent calls are concurrent; dependent calls are sequential.
4. System logs always explain which step failed and how long each step took.
5. Business audit for Orchestra workflows is written once, after success, without blocking the user action on log failure.
6. Hot-path latency regression from the extra hop is measured and remains small; multi-call flows are equal or faster.

---

## Open questions (resolve before or during Phase 1)

1. Exact initial pass-through RPC list (derive from current UI call sites, not from a full domain mirror).
   - **Resolved (Phase 1):** `GetUserProfile`, `ListMyOrganizations` (read-only).
2. Whether org-without-defaults and identity-without-profile remain explicitly accepted partial states.
   - **Open** — applies only when Phase 2 workflows are built.
3. Whether business audit for `EnsureUser` is required in v1 or deferred.
   - **Resolved:** deferred — domain services keep audit ownership; Orchestra writes none in v1.
4. Port number and Compose wiring naming (`orchestra`, `ORCHESTRA_ADDR`).
   - **Resolved:** port `50061`; UI env `ORCHESTRA_ADDR`; Orchestra env `USER_ADDR`, `MEMBERSHIP_ADDR`.
5. Whether read-only agent traffic stays on `agent` or eventually also enters via Orchestra.
   - **Resolved (v1):** stays direct to `agent`; revisit when agent writes exist.

---

## Revision notes

- **2026-12-24 (parallelism audit):** every movement checked against its dependency graph —
  independent legs concurrent (WaitGroup, bounded where data-dependent), dependent legs
  sequential (org gate before data legs, EnsureUser/CreateOrg chains). One miss fixed: member
  profile resolution is now pipelined inside the `ListMembers` leg so it overlaps the capability
  check instead of waiting for the fan-out join.
- **2026-12-24 (Phase 2 workflows):** `EnsureUser` and `CreateOrganizationWithDefaults` implemented
  as sequential-leg workflows behind the same `ORCHESTRA_ADDR` flag, adapted to the real UI flows:
  EnsureUser resolves identity (no caller metadata, interceptor-exempt), then creates a profile
  from the OAuth name/avatar only when `GetUser` says absent — existing profiles are never
  overwritten, profile failures degrade (identity-without-profile accepted). Create-org seeds
  platform defaults (previously nothing called `SeedDefaultEntities`); seed failure after create
  surfaces as the RPC error with the org-without-defaults partial state documented. Audit stays
  with the domain services (no Orchestra appends yet; Phase 4 unchanged). Open questions 2–3
  from the list below are now answered by these designs.
- **2026-12-24 (screen-level redesign):** Orchestra's public API is shaped by UI screens, not
  1:1 domain mirrors. `GetOrganizationMembers`, `GetOrganizationRoles`,
  `GetOrganizationPermissions`, and `GetOrganizationEntities` each reproduce one BFF screen
  route (org gate with 404 parity → concurrent fan-out → best-effort capability/profile
  legs, batched `CheckPermissions`, bounded parallel profile resolution), and the four UI
  GET routes branch to them when `ORCHESTRA_ADDR` is set. Mutations stay direct in the UI
  (write workflows are a later phase).
- **2026-12-24 (Phase 3 pattern introduced):** `GetBootstrap` fans out profile + organizations +
  optional effective permissions concurrently via `sync.WaitGroup` (`internal/orchestration/parallel.go`,
  fail-fast with sibling cancellation; profile `NotFound` = absent profile, the one defined partial
  state). Single-call movements stay sequential — parallelism is only where legs are independent,
  per the policy above. Health checks also fan out with a WaitGroup. UI wiring of `GetBootstrap`
  awaits a page that needs all legs at once; latency measurement with live downstreams still pending.
- **2026-12-24 (logging + structure hardening):** Every movement is tested inside Orchestra
  (unit + bufconn integration, incl. all downstream codes, timeout, nil replies, log records).
  System logging is slog-only (never the audit `log` service) with a custom `trace` level below
  `debug`: trace = movement start / passing health, debug = completion/rejection + duration,
  info = successful request, warn = caller-caused codes, error = operational codes/panics.
  Code is split by concern for an orchestration service: one file per movement under
  `internal/orchestration/`, composition-only `service.go`/`server/grpc.go`, and separate
  auth/clients/loglevel files — not the domain-service layout.
- **2026-12-24 (Phase 1, strangler slice):** Both paths run during migration — the UI keeps its
  direct domain clients and only routes the two read pass-throughs via Orchestra when
  `ORCHESTRA_ADDR` is set (unset = old path, instant rollback). No write is moved in this slice
  (deviating from the Phase 1 exit criteria above), no audit ownership moves, and downstream
  protos are vendored into `orchestra/api/proto` so the Docker build stays self-contained.
  Phase 1 exit (latency p50/p95 before/after) is still to be measured with live downstreams.
- This plan prefers **dependency reduction** (single UI entry point) over a hybrid UI→service + UI→Orchestra model.
- Latency is managed by thin pass-through, warm channels, and concurrent independent calls — not by letting the UI reach around Orchestra.
- Distributed rollback is explicitly out of scope; partial states and optional later compensation are the honest model.
