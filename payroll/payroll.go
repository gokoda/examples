// Package payroll is the payroll service: employees and monthly pay runs
// in Postgres, an HTTP API for people and a gRPC API for services, events
// relayed from the outbox to Pulsar, Redis for caching and idempotency,
// and a job that pays approved pay runs through the bank.
//
// The service is laid out in layers: domain (aggregates and ports), app
// (use cases and views), infrastructure (adapters and modules) and api
// (HTTP and gRPC). Service wires them; cmd/payroll runs it.
package payroll

import (
	"github.com/gokoda/core/gokoda"
	grpcserver "github.com/gokoda/plug/grpc-server"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/telemetry"

	"github.com/gokoda/examples/payroll/api/eventapi"
	"github.com/gokoda/examples/payroll/api/grpcapi"
	"github.com/gokoda/examples/payroll/api/webapi"
	"github.com/gokoda/examples/payroll/app"
	"github.com/gokoda/examples/payroll/infrastructure"
)

// Service assembles the payroll service.
func Service() *gokoda.Service {
	return gokoda.New("payroll").
		Bind(app.Bind, infrastructure.Bind).
		Modules(telemetry.Module()).
		Modules(infrastructure.Modules()...).
		Modules(
			eventapi.Module(),
			httpserver.Module(httpserver.WithControllers(&webapi.Controller{})),
			grpcserver.Module(grpcserver.WithServices(&grpcapi.PayrollService{})),
		)
}
