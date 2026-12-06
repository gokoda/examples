// Package payroll wires the payroll service: employees and monthly pay runs
// in Postgres, an HTTP API for people and a gRPC API for services, events
// relayed from the outbox to Pulsar, Redis for caching and idempotency, and
// a scheduled job that pays approved pay runs through the bank.
//
// New builds the app from a Config; Main loads the Config from PAYROLL_*
// variables and runs it. Everything below is plain constructors handed to
// app.App in start order.
package payroll

import (
	"context"
	"log/slog"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/config"
	"github.com/gokoda/core/log"
	"github.com/gokoda/core/money"
	"github.com/gokoda/core/schedule"
	grpcserver "github.com/gokoda/plug/grpc-server"
	httpclient "github.com/gokoda/plug/http-client"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/pg"
	"github.com/gokoda/plug/pulsar"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/telemetry"
	"github.com/gokoda/porm"

	"github.com/gokoda/examples/payroll/bankclient"
	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/events"
	"github.com/gokoda/examples/payroll/grpcapi"
	"github.com/gokoda/examples/payroll/httpapi"
	"github.com/gokoda/examples/payroll/migrations"
	"github.com/gokoda/examples/payroll/service"
)

// Config is the service's settings; with the PAYROLL prefix they are read
// from PAYROLL_HTTP_ADDR, PAYROLL_PG_URL, PAYROLL_BANK_BASE_URL and so on.
type Config struct {
	HTTP      httpserver.Config `env:"HTTP"`
	GRPC      grpcserver.Config `env:"GRPC"`
	Postgres  pg.Config         `env:"PG"`
	Redis     redis.Config      `env:"REDIS"`
	Pulsar    pulsar.Config     `env:"PULSAR"`
	Bank      httpclient.Config `env:"BANK"`
	Telemetry telemetry.Config  `env:"OTEL"`
	Log       log.Config

	TaxPercent  int64         `env:"TAX_PERCENT" default:"15"`
	PayoutEvery time.Duration `env:"PAYOUT_EVERY" default:"30s"` // zero means 30s
}

// New builds the payroll app. Nothing connects until Run.
func New(ctx context.Context, cfg Config) (*app.App, error) {
	if cfg.PayoutEvery <= 0 {
		cfg.PayoutEvery = 30 * time.Second
	}
	tel, err := telemetry.Setup(ctx, "payroll", cfg.Telemetry)
	if err != nil {
		return nil, err
	}
	logger := slog.New(telemetry.LogHandler(log.New(cfg.Log).Handler()))
	a := app.New("payroll", app.WithLogger(logger))
	ctx = log.WithContext(ctx, a.Logger())

	db, err := pg.Open(ctx, cfg.Postgres)
	if err != nil {
		return nil, err
	}
	rdb, err := redis.Open(ctx, cfg.Redis)
	if err != nil {
		return nil, err
	}
	broker, err := pulsar.Open(ctx, cfg.Pulsar)
	if err != nil {
		return nil, err
	}
	publisher := pulsar.NewPublisher(broker, events.Topic)

	svc := service.New(db, porm.NewRepo[domain.Employee](db), porm.NewRepo[domain.PayRun](db), rdb, money.Percent(cfg.TaxPercent))
	bank := bankclient.New(cfg.Bank)

	web := httpserver.New(cfg.HTTP, httpserver.WithHealth(a.Health()))
	httpapi.Routes(web, svc, rdb)
	rpc := grpcserver.New(cfg.GRPC, grpcserver.WithHealth(a.Health()))
	rpc.Register(grpcapi.Register(svc))

	payouts := schedule.Every("payouts", cfg.PayoutEvery, func(ctx context.Context) error {
		n, err := svc.PayApproved(ctx, bank)
		if n > 0 {
			log.Info(ctx, "paid payslips", "count", n)
		}
		return err
	}, schedule.Singleton(db), schedule.WithTimeout(time.Minute))

	a.Add(
		tel,
		db,
		app.Func("migrations", func(ctx context.Context) error { return pg.Migrate(ctx, db, migrations.FS) }, nil),
		rdb,
		broker,
		publisher,
		porm.NewRelay(db, publisher), // outbox → Pulsar, one replica at a time
		web,
		rpc,
		payouts,
	)
	return a, nil
}

// Main loads the configuration and runs the service until it is stopped.
func Main() error {
	var cfg Config
	if err := config.Load("PAYROLL", &cfg); err != nil {
		return err
	}
	a, err := New(context.Background(), cfg)
	if err != nil {
		return err
	}
	return a.Run(context.Background())
}
