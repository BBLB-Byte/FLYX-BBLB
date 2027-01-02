# BACKEND HTTP HANDLER

**Project:** FLYX-BBLB (forwarding-only private panel)
**Stack:** Go 1.25.0, `net/http`, GORM via Repository pattern
**Module root:** `go-backend/`

## OVERVIEW
HTTP business-logic layer for the FLYX-BBLB admin API. The product surface is
servers, tunnels, forwarding rules, traffic/reliability helpers, and system
settings. Legacy kernel/subscription/share code that remains in this directory
is for reading old deployments and upgrade compatibility; it is not exposed as
a product menu or route.

## STRUCTURE
```
handler/
├── handler.go            # Handler construction, route wiring, login/account helpers
├── control_plane.go      # Record lookups, access checks, node command dispatch
├── forward_mutations.go  # Forward CRUD, pause/resume, batch operations
├── forward_services.go   # Build and sync forward services on nodes
├── forward_rollback.go   # Failed-create rollback + persisted cleanup retries
├── nftables_runtime.go   # nftables mode validation/reconcile
├── realm.go              # Realm engine render/apply/control
├── tunnel_mutations.go   # Tunnel CRUD, ports, entry/exit transitions
├── tunnel_runtime.go     # Tunnel state validation and runtime push
├── node_mutations.go     # Node CRUD, install/upgrade/rollback
├── upgrade.go            # Release upgrade + reconnect reconciliation
├── jobs.go               # Background job scheduling
└── federation*.go        # Legacy compatibility only (not registered product UI)
```

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Forward creation / rollback | `forward_mutations.go`, `forward_rollback.go` | Create rollback removes DB row and any services already pushed; cleanup failures persist in `forward_cleanup_task` |
| Forward runtime sync | `forward_services.go` | GOST services, Realm, and nftables share one entry point |
| Node command transport | `control_plane.go` | `sendNodeCommand*`; raw JWT auth is handled at router/middleware |
| Reconnect reconciliation | `upgrade.go`, `forward_rollback.go` | Pending cleanup retries before normal redeploy |
| Legacy compatibility | `kernel.go`, `subscription.go`, `federation*.go` | Keep old tables/name resolution unless a migration is verified |

## CONVENTIONS
- API envelope: `{code, msg, data, ts}`; code `0` is success.
- Handlers use Repository methods; never call `repo.DB()` directly in handlers.
- GORM models implement `TableName()`; avoid `type:jsonb` / `type:serial`.
- Auth uses the raw JWT in `Authorization` (no `Bearer` prefix).
- Forward creation must only delete the exact service names it created when
  rolling back a failed multi-entry push.

## TESTS / COMMANDS
```bash
cd go-backend
go test ./internal/http/handler/...
go test ./tests/contract/... -run 'ForwardCreate'
go vet ./...
go test -count=1 ./...
```
