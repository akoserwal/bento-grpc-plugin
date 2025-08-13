# Bento gRPC Plugin – Deep Dive

This project adds gRPC input and output components to Bento using the public `service` API. It enables Bento pipelines to ingest from a gRPC server stream and publish to a gRPC client stream, with optional bearer-token auth, custom headers, keepalives, load-balancing, and message size limits.

- Bento site: https://warpstreamlabs.github.io/bento/
- Official plugin example: https://github.com/warpstreamlabs/bento/tree/main/resources/plugin_example
- Public API docs: https://pkg.go.dev/github.com/warpstreamlabs/bento/public/service

## Overview

- `input.grpc`: Connects to a gRPC service and reads a server stream of `Frame` messages via `Subscribe`. Each frame becomes a Bento `Message`.
- `output.grpc`: Connects to a gRPC service and writes Bento messages as `Frame` messages over a client stream via `Publish`.
- Components are registered at startup and exposed via a Bento CLI binary. All built-in components (e.g., `generate`, `stdout`) are also available, so you can mix and match.

Key files:
- Registration: `internal/plugin/register.go`
- Input: `internal/plugin/grpc_input.go`
- Output: `internal/plugin/grpc_output.go`
- Dial/auth options: `internal/plugin/grpc_dialopts.go`
- CLI: `cmd/bento-grpc-plugin/main.go`
- Proto: `proto/ingest.proto` (generated to `pkg/pb/proto`)

## Protocol

`proto/ingest.proto` defines:
- `rpc Publish(stream Frame) returns (PublishResponse)` – client-streaming (used by output)
- `rpc Subscribe(SubscribeRequest) returns (stream Frame)` – server-streaming (used by input)

`Frame` carries opaque `bytes data` and an optional `metadata map<string,string>`.

## Registration and config schema

Components are registered with `service.RegisterInput("grpc", ...)` and `service.RegisterOutput("grpc", ...)` and share these fields:

- `address` (string): server `host:port` to dial
- `bearer_token` (string, optional): adds `Authorization: Bearer <token>` per RPC
- `auth_headers` (map[string]string, optional): extra per-RPC headers
- `authority` (string, optional): override `:authority`
- `user_agent` (string, optional)
- `load_balancing_policy` (string, default `pick_first`): e.g., `round_robin`
- `max_send_msg_bytes` / `max_recv_msg_bytes` (int, optional)
- `keepalive_time` / `keepalive_timeout` (duration, optional)
- `keepalive_permit_without_stream` (bool, optional)
- `tls` (object, optional): enables TLS (system roots). Extend for CA/mTLS in production

Input-only:
- `consumer_id` (string): sent in `SubscribeRequest`

Examples live in `examples/*.yaml`.

## Internal streaming flows

### Output (client-streaming)
File: `internal/plugin/grpc_output.go`

- Connect
  - Builds `[]grpc.DialOption` via `buildDialOptions` using config (bearer/header auth, TLS toggle, keepalive, LB, size limits, authority, user-agent).
  - Dials the server and creates a typed client (`pb.NewBentoIngressClient`).
- Write
  - Converts a Bento `Message` to `Frame` (message body bytes + string metadata).
  - Reuses a persistent `Publish` stream guarded by a mutex.
    - Lazily opens the stream.
    - Sends the frame; on error, closes and reopens the stream once, then retries the send.
  - Returns immediately (stream remains open for subsequent writes).
- Close
  - Calls `CloseAndRecv()` on the stream (response ignored) and closes the connection.

Why persistent? Opening a stream per message causes extra RTTs and reduces throughput; a reusable stream reduces overhead and is friendlier for batching.

### Input (server-streaming)
File: `internal/plugin/grpc_input.go`

- Connect
  - Dials the server, creates the client, and initializes `recvCh`/`errCh`.
- Read
  - Ensures a single background subscribe loop is running.
  - Selects on `recvCh` to emit one `service.Message` per call.
  - On stream end, returns `service.ErrEndOfInput` so Bento stops cleanly.
- Background subscribe loop
  - Executes `Subscribe(consumer_id)` then `Recv()`s frames in a loop.
  - Pushes frames to `recvCh` and errors/EOF to `errCh`.
  - Closes `recvCh` when done so further reads finish deterministically.
- Close
  - Cancels the subscribe context and closes the connection.

Note: Input `AckFunc` is a no-op since the proto doesn’t model acks; extend the proto for reliable delivery semantics.

## Dial options and auth

`internal/plugin/grpc_dialopts.go` composes:
- Transport credentials: TLS (system trust) or insecure (for local testing)
- Per-RPC credentials: bearer token + `auth_headers`
- Keepalive parameters (`keepalive.ClientParameters`)
- Load-balancing policy (via `WithDefaultServiceConfig`)
- Default call options for max send/recv sizes
- Overrides: `WithAuthority`, `WithUserAgent`

Token-auth examples:
- `examples/e2e_output_token.yaml`
- `examples/e2e_input_token.yaml`

## Gaps fixed and why they matter

- Persistent streams
  - Before: a new stream per message/read → overhead, EOF spam.
  - Now: output stream reuse with guarded retry; input background loop with clean end-of-stream.
- CLI and examples
  - Import built-ins, corrected `run` invocation, working configs.
- Auth and options
  - Added bearer token, custom headers, keepalive, LB, authority, user-agent, size limits, and TLS toggle.

## Current limitations and next steps

- Reliability & acks: The proto has no ack/offset semantics. For at-least-once, add message IDs and ack/nack or adopt bidi acks.
- Reconnect/backoff: Implement exponential backoff (input resubscribe; output stream reopen loops) for long-lived workloads.
- TLS/mTLS: Wire CA bundle, `server_name` (SNI), client cert/key (mTLS), and `insecure_skip_verify` for testing only.
- Flush/response handling: If server responses are needed mid-stream, use bidi or introduce a flush policy.
- Metrics/tracing: Add Bento metrics and OpenTelemetry client interceptors.
- Server-side auth enforcement: Add interceptors in the test server to validate tokens/headers.

## Usage quickstart

Run a local test server:
```bash
go run ./cmd/grpc-test-server -addr :50051
```

Input (receive):
```bash
go run ./cmd/bento-grpc-plugin run ./examples/e2e_input.yaml
```

Output (send):
```bash
go run ./cmd/bento-grpc-plugin run ./examples/e2e_output.yaml
```

Token-auth examples:
```bash
export GRPC_BEARER_TOKEN="example-token"
export API_KEY="example-api-key"

go run ./cmd/bento-grpc-plugin run ./examples/e2e_output_token.yaml
go run ./cmd/bento-grpc-plugin run ./examples/e2e_input_token.yaml
```

## Build / lint / protos

```bash
make proto-tools   # install protoc + plugins
make proto         # generate Go from proto
make lint          # run golangci-lint
make build         # compile all packages
```

---
This plugin follows Bento’s plugin patterns and provides a solid base for production gRPC integrations: persistent streams, configurable dialing/auth, and a clean lifecycle. Extend the proto and TLS wiring, and add reconnection/backoff for hardened, long-lived streaming.
