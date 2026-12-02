# TV Poll Service

A high-throughput backend service for real-time voting and live TV/stream polling built with **Go** and **Redis**. Engineered to handle burst traffic with low latency, atomic vote counters, and protection against duplicate submissions.

## Architecture & Flow

```text
┌─────────────┐     ┌──────────────────┐     ┌─────────────────────────────┐
│   Clients   │────▶│  Go HTTP Server  │────▶│      Redis (In-Memory)      │
│ (Burst Load)│     │ (Rate Limit/Auth)│     │ Atomic Counters & Vote Sets │
└─────────────┘     └──────────────────┘     └──────────────┬──────────────┘
                                                            │
                                                            ▼
                                             ┌─────────────────────────────┐
                                             │   Real-Time Aggregation     │
                                             │  (Live Results / Snapshot)  │
                                             └─────────────────────────────┘


                                             Key Engineering Decisions
Atomic Vote Ingestion: Uses Redis atomic operations (INCR / Lua scripts / pipelines) to prevent race conditions under heavy concurrent load without heavy row-level DB locks.

Idempotency & Anti-Spam: Tracks voter identifiers (SET / TTL keys) to prevent duplicate votes within active poll windows.

Fast Read Path: Serves live poll percentages and vote counts directly from memory in sub-millisecond latency.

Graceful Shutdown: Handles SIGINT/SIGTERM signals to drain active HTTP connections cleanly before closing Redis pools.

Tech Stack
Language: Go 1.22+

In-Memory Store: Redis (go-redis)

Transport: REST / JSON over HTTP

Deployment: Docker & Docker Compose


├── cmd/
│   └── server/          # Application entrypoint & graceful shutdown
├── internal/
│   ├── config/          # Environment & service configuration
│   ├── handler/         # HTTP handlers, request validation & routing
│   ├── service/         # Poll lifecycle & vote validation logic
│   └── repository/      # Redis storage layer & atomic operations
├── docker-compose.yml
├── Dockerfile
├── go.mod
└── README.md
