# Lushan Yougoods Responsibility Chain

This backend coordinates the lifecycle of Lushan "Youpin" tea, food, heritage craft and authorized cultural batches between producers, rights holders, inspectors, experience stores and settlement operators. Its source of truth is an embedded SQLite relational database with versioned migrations and durable background work.

The product boundary is responsibility, authorization and traceability. Quantities represent custody under a trace code; this is not a shopping cart, ordering service or general warehouse inventory product.

## Business flows

- Supplier admission and cultural-right grants gate batch submission and inspection acceptance.
- Accepted custody moves through prepared, dispatched and received transfers into store consignment.
- Store redemption is idempotent, quantity-safe and later claimed once by a balanced settlement period.
- Quality disputes isolate saleable custody and can initiate a durable recall and return chain.
- Grant expiry is processed by a recoverable worker which withdraws affected consignments and records audit evidence.

All mutable lifecycle records use versions and conditional SQL. Public multi-entity operations commit their state, batch history, idempotency record, audit record and durable job together. Request and worker contexts reach every SQL operation.

## Local operation

Requires Go 1.26. The defaults create `./data/yougoods.db` and listen on port 8080.

```sh
cp .env.example .env
go run ./cmd/server
```

Environment variables are documented in `.env.example`. Change the bootstrap password in every deployed environment. The default bootstrap inspector exists only to make a fresh local database operable.

Health endpoints:

```text
GET /health/live
GET /health/ready
```

Login returns a revocable opaque bearer token. Every protected response carries `X-Request-ID`; stable JSON errors include the same request ID. Business endpoints cover producers, grants, batches, transfers, sales, disputes and settlements under `/v1`.

## Verification

```sh
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
docker build --platform linux/amd64 -t lushan-yougoods:amd64 .
docker build --platform linux/arm64 -t lushan-yougoods:arm64 .
```

The root Dockerfile builds the actual `./cmd/server` entry with the Go version declared by `go.mod`. Its default entry creates migrations, starts the worker and serves liveness/readiness without additional arguments.
