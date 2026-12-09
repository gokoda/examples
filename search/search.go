// Package search is the search service: it consumes payroll's events from
// Pulsar, looks pay runs up over gRPC, indexes payslips in Elasticsearch
// and serves searches over HTTP.
package search

import (
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/plug/es"
	grpcclient "github.com/gokoda/plug/grpc-client"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/nats"
	"github.com/gokoda/plug/pulsar"
	"github.com/gokoda/plug/telemetry"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/internal/broker"
	"github.com/gokoda/examples/internal/registry"
	"github.com/gokoda/examples/search/api/eventapi"
	"github.com/gokoda/examples/search/api/webapi"
	"github.com/gokoda/examples/search/app"
	"github.com/gokoda/examples/search/infrastructure/esindex"
)

// Service assembles the search service: ES_*, PULSAR_URL (or NATS_URL with
// BROKER=nats),
// PAYROLL_GRPC_TARGET, HTTP_SERVER_ADDR and, to use a registry, DISCOVERY
// configure it.
func Service() *gokoda.Service {
	return gokoda.New("search").
		Bind(func(b *gokoda.Binder) {
			gokoda.Bind[app.Index](b, &esindex.Payslips{})
		}).
		Modules(
			telemetry.Module(),
			es.Module(),
			registry.Module(), // DISCOVERY=etcd: register, and PAYROLL_GRPC_TARGET=discovery:///payroll works
			grpcclient.Module("PAYROLL", payrollv1.NewPayrollServiceClient),
			eventapi.Module(),
			broker.Module(
				pulsar.Module(pulsar.WithEventConsumer(pulsar.ConsumerConfig{Topic: eventapi.PayrollTopic, Subscription: "search"}, &eventapi.Handlers{})),
				nats.Module(nats.WithEventConsumer(nats.ConsumerConfig{Topic: eventapi.PayrollTopic, Subscription: "search"}, &eventapi.Handlers{})),
			),
			httpserver.Module(httpserver.WithControllers(&webapi.Controller{})),
		)
}
