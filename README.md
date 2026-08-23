# Yangquan Digital Infrastructure Platform

This backend coordinates public-data assets, compute capacity, AI workloads, and connected-vehicle scenario deliveries for Yangquan operators. It uses SQLite with versioned migrations, transactional state transitions, an outbox worker, session authentication, and request-scoped error handling.

Run locally:

```bash
GOTOOLCHAIN=local go run ./cmd/server
```

The server exposes `/healthz`, `/readyz`, `/v1/auth/login`, `/v1/assets`, `/v1/compute/pools`, and `/v1/jobs`. Configuration is supplied through `YANGQUAN_DB`, `YANGQUAN_ADDR`, and `YANGQUAN_SESSION_TTL`.
