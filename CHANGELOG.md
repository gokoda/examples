# Changelog

Notable changes to the Gokoda example services. They are applications, not a library: versions mark which Gokoda releases they demonstrate.

## v0.7.1 (2026-12-09)

### Changed

- Requires core v0.7.1 and plug/http-server v0.3.1. Every log line a service writes while handling an HTTP request carries `request_id` (and `caller` when the caller sent `X-Caller`) once, including lines logged without the request's context.

## v0.7.0 (2026-12-09)

### Changed

- Requires core v0.7.0 and plug/http-server v0.3.0. The services now serve their OpenAPI document at `/openapi.yml` and `/openapi.json` and answer `/livez`; their controllers are unchanged, since `httpserver.Server` is still the engine's type.

## v0.6.0 (2026-12-09)

### Added

- Optional service discovery: `DISCOVERY=etcd` adds `plug/etcd` to every service ([`internal/registry`](internal/registry/registry.go)), so the gRPC and HTTP servers register themselves, and payroll calls the bank with `BANK_HTTP_BASE_URL=discovery://bank` and search calls payroll with `PAYROLL_GRPC_TARGET=discovery:///payroll`. By default nothing changes: services reach each other by DNS name.
- `deploy/compose.etcd.yaml` runs the stack that way; it combines with the NATS override.
- The end-to-end test runs a third time, on NATS with etcd discovery.

### Changed

- Requires core v0.6.0, plug/etcd v0.1.0, and plug/grpc-server, grpc-client, http-server and http-client v0.2.0.

## v0.5.1 (2026-12-08)

### Changed

- Requires plug/nats v0.2.0 (broadcast consumers); the examples don't use broadcast yet, so behaviour is unchanged.

## v0.5.0 (2026-12-08)

### Added

- payroll and search run on NATS JetStream as well as Pulsar: `BROKER=nats` (default `pulsar`) sets up `plug/nats` instead of `plug/pulsar` with the same options, through the small `internal/broker` module. Handlers, the events catalog, the outbox and topic names don't change.
- `deploy/compose.nats.yaml`: `docker compose -f deploy/compose.yaml -f deploy/compose.nats.yaml up --build` runs the stack on NATS (about 50 MB) and leaves Pulsar out.
- The end-to-end test runs the pay run from hiring to search on both brokers.

### Changed

- Requires plug/nats v0.1.0.

## v0.4.0 (2026-12-07)

Events go through `plug/events`, as a protobuf envelope.

### Changed

- payroll's events are a protobuf contract: `payroll.v1.PayrollEvent` ([`proto/payroll/v1/events.proto`](proto/payroll/v1/events.proto)), one oneof case per event. `payroll/api/eventapi` declares the topic and encodes the domain events into it with `events.Proto`; the outbox stores the encoded bytes and the relay publishes them as before. **Breaking for consumers of the topic:** messages were JSON.
- The domain events moved from `payroll/events` (removed) into their packages, without tags: `employee.Hired`, `payrun.Created`, `payrun.Approved` and `payrun.Paid`. Event names are unchanged.
- search no longer imports payroll's Go code: `search/api/eventapi` decodes the envelope into its own `PayRunChanged` event, skipping employee events, and declares the topic it reads (`PayrollTopic`).
- The payroll publisher has no default topic (`pulsar.WithPublisher("")`); every event is routed by `eventapi`.
- Requires core v0.4.0, porm v0.4.0, plug/pulsar v0.3.0 and plug/events v0.1.0. Since core v0.3.0, run by hand in a terminal, the services print the Gokoda banner and pretty logs; in compose and the e2e test they still log JSON.
- Since plug/pulsar v0.2.2, Pulsar can create missing topics (`PULSAR_CREATE_TOPICS=true`) and, on local clusters, tenants (`PULSAR_CREATE_TENANTS=true`) where the broker doesn't create them, retrying while a starting broker answers 5xx. The compose stack and e2e test keep the broker's own auto-creation, so nothing else changes.

## v0.3.0 (2026-12-07)

### Changed

- payroll's domain has no persistence detail: `employee.Employee`, `payrun.PayRun` and `payrun.Payslip` lose their `db` and `json` tags, and `ddd.Root` has none (core v0.2.0).
- New package `payroll/infrastructure/records` holds the tables' shape (`records.Employee`, `records.PayRun`, `records.Payslip`); `porm.WithRepo` stores each aggregate through its record with `porm.Via`, and `AutoMigrate` builds the tables from the records. Columns and the stored payslip JSON keys are unchanged, so existing databases need nothing.
- `views.Payslip` is the API's payslip (same JSON as before), instead of the domain's.
- The unit tests' memdb repositories use the same records.
- Requires porm v0.3.0 and core v0.2.0.

## v0.2.0 (2026-12-07)

### Changed

- payroll creates its tables from its aggregates with porm's `AutoMigrate` instead of a goose SQL migration: `infrastructure/migrations` is gone, `pg.Module()` takes no migrations, and `porm.Module` adds `porm.Index("status", "create_time")` for `ApprovedRuns` and `porm.AutoMigrate()`.
- `PayRun.period` is tagged `db:",unique"`, so the one-run-per-month rule is a unique index as before.
- Requires porm v0.2.0.

### Upgrading a database made by v0.1.0

The tables match, so nothing is rebuilt; porm only adds the index `pay_runs_status_create_time_idx`. The old `pay_runs_status` index and goose's `goose_db_version` table can be dropped by hand.

## v0.1.0 (2026-12-06)

First release: three services built on every Gokoda module.

- **payroll**: `Employee` and `PayRun` aggregates, HTTP and gRPC APIs, Postgres repositories through porm with the outbox relay, a Redis cache, Pulsar events, a retried HTTP client for the bank, and a payout job on one replica at a time.
- **search**: projects payroll's events into Elasticsearch, calls payroll over gRPC, and serves searches over HTTP.
- **bank**: a stand-in bank API.
- Docker Compose deployment, a Dockerfile per service, unit tests, an end-to-end test against real Postgres, Pulsar, Redis and Elasticsearch, and CI.
