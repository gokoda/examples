// Package infrastructure binds the domain's ports to their adapters and
// lists the modules payroll runs on.
package infrastructure

import (
	"context"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/core/log"
	"github.com/gokoda/core/schedule"
	httpclient "github.com/gokoda/plug/http-client"
	"github.com/gokoda/plug/nats"
	"github.com/gokoda/plug/pg"
	"github.com/gokoda/plug/pulsar"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/porm"

	"github.com/gokoda/examples/internal/broker"
	"github.com/gokoda/examples/internal/registry"
	payrollapp "github.com/gokoda/examples/payroll/app"
	"github.com/gokoda/examples/payroll/app/services"
	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
	"github.com/gokoda/examples/payroll/infrastructure/bank"
	"github.com/gokoda/examples/payroll/infrastructure/records"
	"github.com/gokoda/examples/payroll/infrastructure/repositories"
)

// Modules are the integrations payroll needs: Postgres (POSTGRES_*) with
// its repositories and the outbox relay, each aggregate stored through its
// record in package records, whose tables porm creates and extends at
// start-up (no SQL files), Redis (REDIS_*), Pulsar (PULSAR_URL) or NATS
// (NATS_URL, with BROKER=nats) for publishing the events api/eventapi
// declares, and the bank's API
// (BANK_HTTP_BASE_URL).
func Modules() []gokoda.Module {
	return []gokoda.Module{
		pg.Module(),
		porm.Module(
			porm.WithRepo[employee.Employee](porm.Via[records.Employee]()),
			porm.WithRepo[payrun.PayRun](porm.Via[records.PayRun](), porm.Index("status", "create_time")), // Approved
			porm.WithRelay(),
			porm.AutoMigrate(),
		),
		redis.Module(),
		// No default topic: eventapi routes every event.
		broker.Module(pulsar.Module(pulsar.WithPublisher("")), nats.Module(nats.WithPublisher(""))),
		registry.Module(), // DISCOVERY=etcd: register, and BANK_HTTP_BASE_URL=discovery://bank works
		httpclient.Module("BANK", bank.New),
	}
}

// Bind binds the repository ports and schedules the payouts.
func Bind(b *gokoda.Binder) {
	gokoda.Bind[employee.Repository](b, &repositories.Employees{})
	gokoda.Bind[payrun.Repository](b, &repositories.PayRuns{})
	b.Provide(newPayoutJob)
}

// PayoutJob pays approved pay runs every PAYROLL_PAYOUT_EVERY, on one
// replica at a time (a Postgres lock).
type PayoutJob struct{ app.Component }

func newPayoutJob(db *pg.DB, payouts *services.PayoutService, s *payrollapp.Settings) *PayoutJob {
	return &PayoutJob{schedule.Every("payouts", s.PayoutEvery, func(ctx context.Context) error {
		n, err := payouts.PayApproved(ctx)
		if n > 0 {
			log.Info(ctx, "paid payslips", "count", n)
		}
		return err
	}, schedule.Singleton(db), schedule.WithTimeout(time.Minute))}
}
