// Package service is payroll's application layer: each method is one use
// case, loading aggregates, calling their methods and saving them (which
// also queues their events in the outbox). Transports (HTTP, gRPC, the
// payout job) call it; it never sees a request or a broker.
package service

import (
	"context"
	"errors"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/log"
	"github.com/gokoda/core/money"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/redis/cache"
	"github.com/gokoda/porm"

	"github.com/gokoda/examples/payroll/domain"
)

// Bank sends money. Transfers are idempotent by key: repeating a key
// returns the first transfer instead of paying twice.
type Bank interface {
	Transfer(ctx context.Context, key, account string, amount money.Amount) (transferID string, err error)
}

// Service runs payroll's use cases.
type Service struct {
	db        porm.Transactor
	employees *porm.Repo[domain.Employee]
	payruns   *porm.Repo[domain.PayRun]
	cache     redis.Store
	taxRate   money.BasisPoints
	now       func() time.Time
}

// New returns a Service. In production db is a *pg.DB and the repositories
// come from porm.NewRepo; in tests, a memdb.DB and memdb.Repo.
func New(db porm.Transactor, employees *porm.Repo[domain.Employee], payruns *porm.Repo[domain.PayRun], c redis.Store, taxRate money.BasisPoints) *Service {
	return &Service{db: db, employees: employees, payruns: payruns, cache: c, taxRate: taxRate, now: time.Now}
}

// HireInput is what Hire needs.
type HireInput struct {
	Name        string
	Email       string
	Salary      money.Amount
	BankAccount string
}

// Hire adds an employee; a taken email is an errs.KindConflict error.
func (s *Service) Hire(ctx context.Context, in HireInput) (*domain.Employee, error) {
	e, err := domain.Hire(in.Name, in.Email, in.Salary, in.BankAccount, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.employees.Save(ctx, e); err != nil {
		if errs.Is(err, errs.KindConflict) {
			return nil, errs.Conflict("%s is already on the payroll", e.Email).WithCode("email_taken")
		}
		return nil, err
	}
	return e, nil
}

// Employee returns one employee.
func (s *Service) Employee(ctx context.Context, id string) (*domain.Employee, error) {
	return s.employees.Find(ctx, id)
}

// Employees returns a page of employees, newest first; pass the previous
// page's Next as after.
func (s *Service) Employees(ctx context.Context, after string, limit int) (porm.Page[domain.Employee], error) {
	return s.employees.Order("hired_at DESC").Limit(limit).After(after).Page(ctx)
}

// CreatePayRun calculates a draft pay run for period from everyone on the
// payroll. There can be one pay run per period.
func (s *Service) CreatePayRun(ctx context.Context, period string) (*domain.PayRun, error) {
	var p *domain.PayRun
	err := porm.Tx(ctx, s.db, func(ctx context.Context) error {
		exists, err := s.payruns.Where("period = ?", period).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return errs.Conflict("there is already a pay run for %s", period).WithCode("payrun_exists")
		}
		staff, err := s.employees.Order("hired_at").All(ctx)
		if err != nil {
			return err
		}
		if p, err = domain.NewPayRun(period, staff, s.taxRate, s.now()); err != nil {
			return err
		}
		return s.payruns.Save(ctx, p)
	})
	return p, err
}

// PayRun returns a pay run, from the cache when it can.
func (s *Service) PayRun(ctx context.Context, id string) (*domain.PayRun, error) {
	return cache.GetOrLoad(ctx, s.cache, cacheKey(id), 5*time.Minute, func(ctx context.Context) (*domain.PayRun, error) {
		return s.payruns.Find(ctx, id)
	})
}

// Approve releases a draft pay run for payment.
func (s *Service) Approve(ctx context.Context, id, by string) (*domain.PayRun, error) {
	p, err := s.update(ctx, id, func(p *domain.PayRun) error { return p.Approve(by, s.now()) })
	return p, err
}

// PayApproved pays every unpaid payslip of approved pay runs through bank
// and returns how many payslips it paid. Transfers are keyed by payslip ID,
// so a crash between paying and saving is safe to retry: the bank returns
// the same transfer.
func (s *Service) PayApproved(ctx context.Context, bank Bank) (int, error) {
	runs, err := s.payruns.Where("status = ?", domain.StatusApproved).Order("created_at").All(ctx)
	if err != nil {
		return 0, err
	}
	paid := 0
	var failures []error
	for _, run := range runs {
		transfers := map[string]string{}
		for _, slip := range run.Unpaid() {
			id, err := bank.Transfer(ctx, slip.ID, slip.BankAccount, slip.Net)
			if err != nil {
				log.Warn(ctx, "payout failed; will retry", "pay_run", run.ID, "payslip", slip.ID, "err", err)
				failures = append(failures, err)
				continue
			}
			transfers[slip.ID] = id
		}
		if len(transfers) == 0 {
			continue
		}
		_, err := s.update(ctx, run.ID, func(p *domain.PayRun) error {
			for slip, tr := range transfers {
				if err := p.RecordTransfer(slip, tr, s.now()); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			failures = append(failures, err)
			continue
		}
		paid += len(transfers)
	}
	return paid, errors.Join(failures...)
}

// update loads a pay run, changes it and saves it in one transaction, then
// drops it from the cache. A concurrent change makes Save fail with
// errs.KindConflict (code version_conflict) rather than lose an update.
func (s *Service) update(ctx context.Context, id string, change func(*domain.PayRun) error) (*domain.PayRun, error) {
	var p *domain.PayRun
	err := porm.Tx(ctx, s.db, func(ctx context.Context) error {
		var err error
		if p, err = s.payruns.Find(ctx, id); err != nil {
			return err
		}
		if err := change(p); err != nil {
			return err
		}
		return s.payruns.Save(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	if err := cache.Delete(ctx, s.cache, cacheKey(id)); err != nil {
		log.Warn(ctx, "cache invalidation failed", "pay_run", id, "err", err)
	}
	return p, nil
}

func cacheKey(id string) string { return "payrun:" + id }
