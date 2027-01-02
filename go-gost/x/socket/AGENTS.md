# GOST SOCKET KNOWLEDGE BASE

**Project:** FLYX-BBLB Agent
**Stack:** Go 1.25.0, GOST core, gorilla/websocket
**Module root:** `go-gost/x/` (independent module; main agent is `go-gost/`)

## OVERVIEW
WebSocket reporter and socket utilities that connect the Agent to the panel.
The reporter dispatches service commands and sends telemetry/command responses.

## STRUCTURE
| File | Role |
|------|------|
| `websocket_reporter.go` | Agent-to-panel telemetry and command dispatch |
| `service.go` | Service create/update/delete/pause/resume orchestration |
| `kernel_commands.go` | Kernel command handling |
| `host_facts.go`, `tuning*.go` | Host inventory and tuning helpers |
| `traffic_guard.go` | Agent-side traffic guard persistence |

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Panel reporting | `websocket_reporter.go` | Real-time system info and command responses |
| Command handling | `websocket_reporter.go` | `AddService`, `UpdateService`, `DeleteService`, `KernelApply`, upgrade, etc. |
| Service rollback | `service.go` | `updateServices` restores previous runtime on parse/register failure |

## CONVENTIONS
- All panel communication is AES-encrypted using the node `secret` as PSK.
- `go-gost/x` has its own `go.mod`; run Go commands from that directory.
- Do not edit generated protobuf files under `internal/util/grpc/proto/`.

## COMMANDS
```bash
# Module containing this package
cd go-gost/x
go test ./socket/...
go test ./...

# Main agent module (uses x via replace ./x)
cd ../..
go test ./...
CGO_ENABLED=0 go build .
```

On non-Linux hosts some OS-specific socket tests cannot compile; CI runs the
full `go test ./...` matrix on Linux with Go 1.25.
