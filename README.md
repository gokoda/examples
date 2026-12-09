# Gokoda examples

**Gokoda** = **Go** + **okada**, the motorbike taxi that gets you anywhere in Salone (Sierra Leone): quick, light, and through any traffic.

A small payroll system built from every Gokoda package: three services that hire employees, calculate monthly pay runs, pay them through a bank and make payslips searchable.

```
          HTTP :8080            Pulsar or NATS: payroll-events              HTTP :8081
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

### On NATS instead of Pulsar

```sh
docker compose -f deploy/compose.yaml -f deploy/compose.nats.yaml up --build
```

Payroll and search read `BROKER` (`pulsar` by default, or `nats`) and set up [`plug/pulsar`](https://github.com/gokoda/plug/tree/main/pulsar) or [`plug/nats`](https://github.com/gokoda/plug/tree/main/nats) with the same options ([`internal/broker`](internal/broker/broker.go)). Nothing else in them changes: the same handlers, events catalog, outbox and topics. NATS with JetStream runs in about 50 MB of memory instead of Pulsar's 1 GB or more, so the override leaves Pulsar out.

### Finding each other through etcd

```sh
docker compose -f deploy/compose.yaml -f deploy/compose.etcd.yaml up --build
```

With `DISCOVERY=etcd`, each service adds [`plug/etcd`](https://github.com/gokoda/plug/tree/main/etcd) ([`internal/registry`](internal/registry/registry.go)): its gRPC and HTTP servers register their container address under the service's name, and payroll and search call bank and payroll by name, with `BANK_HTTP_BASE_URL=discovery://bank` and `PAYROLL_GRPC_TARGET=discovery:///payroll`. Compose, Kubernetes and Railway already give every service a DNS name, so the default setup needs none of this. The override shows how discovery works for setups DNS doesn't cover, such as VMs. It combines with the NATS override.

## How a service is put together

Each service follows the same layout, so its code is only domain, use cases and handlers:

```
payroll/
  domain/          aggregates with private state and no tags, their events and ports (Repository, Bank)
  app/             use cases (services) and the views the APIs return
  infrastructure/  adapters for the ports (records: the tables; repositories: queries) and the module list
  api/             webapi (HTTP controllers), grpcapi (gRPC services) and eventapi (the events it publishes or consumes)
  payroll.go       Service(): gokoda.New("payroll").Bind(...).Modules(...)
cmd/payroll/       main: payroll.Service().Start()
```

```go
gokoda.New("payroll").
	Bind(app.Bind, infrastructure.Bind).
	Modules(telemetry.Module(), pg.Module(),
		porm.Module(porm.WithRepo[employee.Employee](porm.Via[records.Employee]()),
			porm.WithRepo[payrun.PayRun](porm.Via[records.PayRun](), porm.Index("status", "create_time")),
			porm.WithRelay(), porm.AutoMigrate()), // aggregates stored through records; tables from the records
		redis.Module(), pulsar.Module(pulsar.WithPublisher("")), httpclient.Module("BANK", bank.New),
		eventapi.Module(), // each event to its topic, as a protobuf envelope
		httpserver.Module(httpserver.WithControllers(&webapi.Controller{})),
		grpcserver.Module(grpcserver.WithServices(&grpcapi.PayrollService{})))
```

Modules read fixed environment variables (`POSTGRES_URL`, `REDIS_ADDRS`, `PULSAR_URL`, `ES_ADDRESSES`, `HTTP_SERVER_ADDR`, `GRPC_SERVER_ADDR`, `BANK_HTTP_BASE_URL`, `PAYROLL_GRPC_TARGET`, `OTEL_ENDPOINT`, `LOG_LEVEL`…). Controllers, gRPC services and event handlers declare what they use as fields; use cases are built automatically and their ports are filled from the bindings:

```go
type Controller struct {
	PayRuns *services.PayRunService // built and injected
}

type PayRunService struct {
	PayRuns  payrun.Repository // bound to repositories.PayRuns, which embeds the injected *porm.Repo
	Cache    redis.Store
	Settings *app.Settings
}
```

Aggregates keep their state private (`ddd.Root` brings id, version and create, update and delete times); porm maps the private fields to columns with no conversion code.

## Events

The domain records plain events (`employee.Hired`, `payrun.Approved`, …). [`payroll/api/eventapi`](payroll/api/eventapi/eventapi.go) declares where they go and how they look on the wire, with `plug/events`:

```go
events.Module(
	events.Topic(Topic, events.Proto(encode, nil),
		employee.Hired{}, payrun.Created{}, payrun.Approved{}, payrun.Paid{}),
)
```

`encode` builds a `payroll.v1.PayrollEvent` ([`events.proto`](proto/payroll/v1/events.proto)), so the contract is the protobuf schema, not Go code. porm writes the encoded events to the outbox with the aggregate, and the relay publishes them to the topic.

[`search/api/eventapi`](search/api/eventapi/eventapi.go) declares the same topic with a `decode` function that turns the envelope into search's own `PayRunChanged` event. It skips employee events, and its handler takes `PayRunChanged`:

```go
events.Module(events.Topic(PayrollTopic, events.Proto(nil, decode)))
event.Handle(m, func(ctx context.Context, e PayRunChanged) error { return h.Projector.Project(ctx, e.PayRunID) })
```

## What each package does here

| Package | Where |
| --- | --- |
| `core/gokoda`, `core/di` | every `Service()`: modules, bindings and field injection; components start in dependency order |
| `core/ddd`, `core/money`, `ids` | [`payroll/domain`](payroll/domain): `Employee` and `PayRun` aggregates with exact money, rules and recorded events |
| `core/errs` | everywhere: kinds become HTTP statuses and gRPC codes and back |
| `core/event`, `plug/events` | payroll's [`eventapi`](payroll/api/eventapi) publishes a protobuf envelope; search's [`eventapi`](search/api/eventapi) decodes it into its own event and routes it with `event.Handle` |
| `core/schedule` | payroll's payout job, one replica at a time through a Postgres lock |
| `porm`, `plug/pg` | payroll's repositories, optimistic locking, keyset paging, pure domain models stored through persistence records (`Via`), tables created from the records (`AutoMigrate`) and the outbox relay |
| `plug/http-server` | the payroll, search and bank APIs |
| `plug/http-client` | payroll's [bank adapter](payroll/infrastructure/bank), retried safely with an Idempotency-Key |
| `plug/grpc-server`, `plug/grpc-client` | payroll serves [`payroll.v1`](proto/payroll/v1/payroll.proto); search calls it |
| `plug/pulsar`, `plug/nats` | the outbox relay publishes to Pulsar or NATS (`BROKER`); search consumes with retries, per-key order and a dead-letter topic |
| `plug/redis` | cached pay runs, idempotent `POST /payruns`, idempotent bank transfers |
| `plug/es` | search's payslips index and keyset-paged search |
| `plug/telemetry` | traces and logs with trace IDs, exported to Jaeger |
| `core/discovery`, `plug/etcd` | optional (`DISCOVERY=etcd`): the servers register in etcd, and payroll and search find bank and payroll by name |

## Tests

```sh
go test ./...                     # no Docker: memdb, memredis and in-process servers
go test -tags integration ./e2e   # all three services against real Postgres, Redis and Elasticsearch: on Pulsar, on NATS, and on NATS with etcd discovery
```

The unit tests run the use cases and APIs on the in-memory fakes and check that each service's wiring resolves. The end-to-end test starts the infrastructure with testcontainers, runs the three services in-process and takes a pay run from hire to search.

## Regenerating the gRPC code

```sh
buf generate    # needs protoc-gen-go and protoc-gen-go-grpc on PATH
```

## Changes

See [CHANGELOG.md](CHANGELOG.md).

## License

MIT
