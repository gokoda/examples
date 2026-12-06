// Package search wires the search service: it consumes payroll's events
// from Pulsar, looks pay runs up over gRPC, indexes payslips in
// Elasticsearch and serves searches over HTTP.
//
// Unlike payroll, which passes constructors to app.App by hand, this
// service is wired with github.com/gokoda/core/di to show the container:
// providers are plain constructors, and AddTo starts the components in
// dependency order.
package search

import (
	"context"
	"log/slog"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/config"
	"github.com/gokoda/core/di"
	"github.com/gokoda/core/log"
	"github.com/gokoda/plug/es"
	grpcclient "github.com/gokoda/plug/grpc-client"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/pulsar"
	"github.com/gokoda/plug/telemetry"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/events"
)

// Config is the service's settings, read from SEARCH_* variables.
type Config struct {
	HTTP          httpserver.Config `env:"HTTP"`
	Elasticsearch es.Config         `env:"ES"`
	Pulsar        pulsar.Config     `env:"PULSAR"`
	Payroll       grpcclient.Config `env:"PAYROLL"` // SEARCH_PAYROLL_TARGET=payroll:9090
	Telemetry     telemetry.Config  `env:"OTEL"`
	Log           log.Config
}

// New builds the search app. Nothing connects until Run.
func New(ctx context.Context, cfg Config) (*app.App, error) {
	tel, err := telemetry.Setup(ctx, "search", cfg.Telemetry)
	if err != nil {
		return nil, err
	}
	a := app.New("search", app.WithLogger(slog.New(telemetry.LogHandler(log.New(cfg.Log).Handler()))))
	a.Add(tel)

	c := di.New()
	di.Supply(c, log.WithContext(ctx, a.Logger()))
	di.Supply(c, cfg.HTTP)
	di.Supply(c, cfg.Elasticsearch)
	di.Supply(c, cfg.Pulsar)
	di.Supply(c, cfg.Payroll)
	di.Provide(c, es.Open)
	di.Provide(c, pulsar.Open)
	di.Provide(c, func(ctx context.Context, cfg grpcclient.Config) (*grpcclient.Conn, error) {
		return grpcclient.Dial(ctx, cfg, grpcclient.WithCaller("search"))
	})
	di.Provide(c, func(conn *grpcclient.Conn) payrollv1.PayrollServiceClient {
		return payrollv1.NewPayrollServiceClient(conn)
	})
	di.Provide(c, NewProjector)
	di.Provide(c, func(client *pulsar.Client, p *Projector) *pulsar.Consumer[[]byte] {
		return pulsar.NewEventConsumer(client, pulsar.ConsumerConfig{Topic: events.Topic, Subscription: "search"}, p.Mux())
	})
	di.Provide(c, func(cfg httpserver.Config, client *es.Client) *httpserver.Server {
		srv := httpserver.New(cfg, httpserver.WithHealth(a.Health()))
		Routes(srv, client)
		return srv
	})
	if err := c.AddTo(a); err != nil {
		return nil, err
	}
	return a, nil
}

// Main loads the configuration and runs the service until it is stopped.
func Main() error {
	var cfg Config
	if err := config.Load("SEARCH", &cfg); err != nil {
		return err
	}
	a, err := New(context.Background(), cfg)
	if err != nil {
		return err
	}
	return a.Run(context.Background())
}
