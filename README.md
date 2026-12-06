# Gokoda examples

**Gokoda** = **Go** + **okada**, the motorbike taxi that gets you anywhere in Salone (Sierra Leone): quick, light, and through any traffic.

A small payroll system built from every Gokoda package: three services that hire employees, calculate monthly pay runs, pay them through a bank and make payslips searchable.

```
          HTTP :8080                 Pulsar: payroll-events                 HTTP :8081
 people ───────────▶ payroll ──outbox──relay──────────────────▶ search ◀─────────── people
                     │  │  ▲                                     │  │
            Postgres ┘  │  └─────────────── gRPC :9090 ──────────┘  └ Elasticsearch
              Redis ────┤   (search looks up pay runs and employees)
                        └─ HTTP (every 30s: pay approved runs) ──▶ bank ── Redis
```

## Run it

```sh
docker compose -f deploy/compose.yaml up --build

curl -s localhost:28080/employees -d '{"name":"Ada","email":"ada@example.com","salary":"2500.00","currency":"SLE","bank_account":"ACC-1"}'
curl -s localhost:28080/payruns -H 'Idempotency-Key: dec-1' -d '{"period":"2026-12"}'           # → "id": "prun_…"
curl -s localhost:28080/payruns/prun_…/approve -d '{"approved_by":"cfo"}'
curl -s localhost:28080/payruns/prun_…                                                         # "paid" within 10s
curl -s 'localhost:28081/payslips?q=ada'                                                       # indexed by search
```

Traces for every request, query, cache call, event and search land in Jaeger at http://localhost:16686.

## What each package does here

| Package | Where |
| --- | --- |
| `core/app`, `core/config`, `core/log` | every `New` and `Main`: settings from `PAYROLL_*`, `SEARCH_*`, `BANK_*`; components started in order and stopped in reverse |
| `core/ddd`, `core/money`, `ids` | [`payroll/domain`](payroll/domain): `Employee` and `PayRun` aggregates with exact money, rules and recorded events |
| `core/errs` | everywhere: kinds become HTTP statuses and gRPC codes and back |
| `core/event` | [`payroll/events`](payroll/events) is the contract; search routes it with `event.Handle` |
| `core/schedule` | payroll's payout job, one replica at a time through a Postgres lock |
| `core/di` | [`search`](search/search.go) is wired with the container; payroll and bank by hand, for comparison |
| `porm`, `plug/pg` | payroll's repositories, transactions, optimistic locking, keyset paging, migrations and the outbox relay |
| `plug/http-server` | the payroll, search and bank APIs |
| `plug/http-client` | payroll's [bank client](payroll/bankclient), retried safely with an Idempotency-Key |
| `plug/grpc-server`, `plug/grpc-client` | payroll serves [`payroll.v1`](proto/payroll/v1/payroll.proto); search calls it |
| `plug/pulsar` | the outbox relay publishes to Pulsar; search consumes with retries and a dead-letter topic |
| `plug/redis` | cached pay runs, idempotent `POST /payruns`, idempotent bank transfers |
| `plug/es` | search's payslips index and keyset-paged search |
| `plug/telemetry` | traces and logs with trace IDs, exported to Jaeger |

## Tests

```sh
go test ./...    # no Docker: memdb, memredis and in-process servers
```

The unit tests run the use cases, HTTP and gRPC APIs on the in-memory fakes.

## Regenerating the gRPC code

```sh
buf generate    # needs protoc-gen-go and protoc-gen-go-grpc on PATH
```

## License

MIT
