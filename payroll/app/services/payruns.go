package services

import (
	"context"
	"errors"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/log"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/redis/cache"

	"github.com/gokoda/examples/payroll/app"
	"github.com/gokoda/examples/payroll/app/views"
	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
)

// PayRunService calculates, approves and shows pay runs.
type PayRunService struct {
	PayRuns   payrun.Repository
	Employees employee.Repository
	Cache     redis.Store
	Settings  *app.Settings
}

// Create calculates the draft pay run for period from everyone on the
// payroll. There is one pay run per period.
func (s *PayRunService) Create(ctx context.Context, period string) (views.PayRun, error) {
	if _, err := s.PayRuns.ForPeriod(ctx, period); err == nil {
		return views.PayRun{}, errs.Conflict("there is already a pay run for %s", period).WithCode("payrun_exists")
	} else if !errs.Is(err, errs.KindNotFound) {
		return views.PayRun{}, err
	}
	staff, err := s.Employees.All(ctx)
	if err != nil {
		return views.PayRun{}, err
	}
	p, err := payrun.Calculate(period, staff, s.Settings.TaxRate())
	if err != nil {
		return views.PayRun{}, err
	}
	if err := s.PayRuns.Save(ctx, p); err != nil {
		if errs.Is(err, errs.KindConflict) { // another request created it first
			return views.PayRun{}, errs.Conflict("there is already a pay run for %s", period).WithCode("payrun_exists")
		}
		return views.PayRun{}, err
	}
	return views.FromPayRun(p), nil
}

// Get returns a pay run, from the cache when it can.
func (s *PayRunService) Get(ctx context.Context, id string) (views.PayRun, error) {
	return cache.GetOrLoad(ctx, s.Cache, cacheKey(id), 5*time.Minute, func(ctx context.Context) (views.PayRun, error) {
		p, err := s.PayRuns.Find(ctx, id)
		if err != nil {
			return views.PayRun{}, err
		}
		return views.FromPayRun(p), nil
	})
}

// Approve releases a draft for payment.
func (s *PayRunService) Approve(ctx context.Context, id, by string) (views.PayRun, error) {
	p, err := s.PayRuns.Find(ctx, id)
	if err != nil {
		return views.PayRun{}, err
	}
	if err := p.Approve(by); err != nil {
		return views.PayRun{}, err
	}
	if err := s.save(ctx, p); err != nil {
		return views.PayRun{}, err
	}
	return views.FromPayRun(p), nil
}

// save saves a changed pay run (optimistic locking turns a concurrent
// change into errs.KindConflict) and drops it from the cache.
func (s *PayRunService) save(ctx context.Context, p *payrun.PayRun) error {
	if err := s.PayRuns.Save(ctx, p); err != nil {
		return err
	}
	if err := cache.Delete(ctx, s.Cache, cacheKey(p.ID())); err != nil {
		log.Warn(ctx, "cache invalidation failed", "pay_run", p.ID(), "err", err)
	}
	return nil
}

// PayoutService pays approved pay runs through the bank.
type PayoutService struct {
	PayRuns *PayRunService
	Bank    payrun.Bank
}

// PayApproved pays every unpaid payslip of approved pay runs and returns
// how many it paid. Transfers are keyed by payslip ID, so a crash between
// paying and saving is safe to retry: the bank returns the same transfer.
func (s *PayoutService) PayApproved(ctx context.Context) (int, error) {
	runs, err := s.PayRuns.PayRuns.Approved(ctx)
	if err != nil {
		return 0, err
	}
	paid := 0
	var failures []error
	for _, run := range runs {
		changed := 0
		for _, slip := range run.Unpaid() {
			id, err := s.Bank.Transfer(ctx, slip.ID, slip.BankAccount, slip.Net)
			if err != nil {
				log.Warn(ctx, "payout failed; will retry", "pay_run", run.ID(), "payslip", slip.ID, "err", err)
				failures = append(failures, err)
				continue
			}
			if err := run.RecordTransfer(slip.ID, id); err != nil {
				failures = append(failures, err)
				continue
			}
			changed++
		}
		if changed == 0 {
			continue
		}
		if err := s.PayRuns.save(ctx, run); err != nil {
			failures = append(failures, err)
			continue
		}
		paid += changed
	}
	return paid, errors.Join(failures...)
}

func cacheKey(id string) string { return "payrun:" + id }
