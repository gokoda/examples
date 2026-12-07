package services_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	"github.com/gokoda/plug/redis/memredis"
	"github.com/gokoda/porm"
	"github.com/gokoda/porm/memdb"

	"github.com/gokoda/examples/payroll/app"
	"github.com/gokoda/examples/payroll/app/services"
	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
	"github.com/gokoda/examples/payroll/infrastructure/records"
	"github.com/gokoda/examples/payroll/infrastructure/repositories"
)

// fakeBank pays everything except accounts in down, idempotently by key.
type fakeBank struct {
	mu        sync.Mutex
	transfers map[string]string
	down      map[string]bool
}

func (b *fakeBank) Transfer(_ context.Context, key, account string, _ money.Amount) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.down[account] {
		return "", errs.Unavailable("bank down for %s", account)
	}
	if id, ok := b.transfers[key]; ok {
		return id, nil
	}
	id := fmt.Sprintf("tr_%d", len(b.transfers)+1)
	b.transfers[key] = id
	return id, nil
}

type env struct {
	db        *memdb.DB
	cache     *memredis.Store
	employees *services.EmployeeService
	payruns   *services.PayRunService
	payouts   *services.PayoutService
	bank      *fakeBank
}

// newEnv wires the use cases by hand on the in-memory fakes, exactly as
// the service's modules wire them on Postgres and Redis.
func newEnv() env {
	db, cache := memdb.New(), memredis.New()
	emps := &repositories.Employees{Repo: memdb.Repo[employee.Employee](db, porm.Via[records.Employee]())}
	runs := &repositories.PayRuns{Repo: memdb.Repo[payrun.PayRun](db, porm.Via[records.PayRun]())}
	e := env{db: db, cache: cache, bank: &fakeBank{transfers: map[string]string{}, down: map[string]bool{}}}
	e.employees = &services.EmployeeService{Employees: emps}
	e.payruns = &services.PayRunService{PayRuns: runs, Employees: emps, Cache: cache, Settings: &app.Settings{TaxPercent: 15}}
	e.payouts = &services.PayoutService{PayRuns: e.payruns, Bank: e.bank}
	return e
}

func (e env) hire(t *testing.T, name string) {
	t.Helper()
	_, err := e.employees.Hire(context.Background(), employee.Spec{Name: name, Email: name + "@example.com", Salary: money.New(1_000_00, "SLE"), BankAccount: "ACC-" + name})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHireAndList(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	for i := range 5 {
		e.hire(t, fmt.Sprintf("e%d", i))
		time.Sleep(time.Millisecond)
	}
	_, err := e.employees.Hire(ctx, employee.Spec{Name: "dup", Email: "E0@example.com", Salary: money.New(1, "SLE"), BankAccount: "x"})
	if errs.Code(err) != "email_taken" {
		t.Errorf("duplicate email = %v", err)
	}
	items, next, err := e.employees.List(ctx, "", 3)
	if err != nil || len(items) != 3 || items[0].Name != "e4" || next == "" {
		t.Fatalf("page 1 = %+v, %q, %v", items, next, err)
	}
	items, next, _ = e.employees.List(ctx, next, 3)
	if len(items) != 2 || next != "" {
		t.Errorf("page 2 = %d items, next %q", len(items), next)
	}
	if n := len(e.db.Messages()); n != 5 {
		t.Errorf("outbox has %d messages, want 5", n)
	}
}

func TestPayRunFlow(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	e.hire(t, "ada")
	e.hire(t, "bo")

	p, err := e.payruns.Create(ctx, "2026-12")
	if err != nil || p.Total != money.New(1_700_00, "SLE") || p.Status != "draft" {
		t.Fatalf("create = %+v, %v", p, err)
	}
	if _, err := e.payruns.Create(ctx, "2026-12"); errs.Code(err) != "payrun_exists" {
		t.Errorf("second run for the period = %v", err)
	}
	if _, err := e.payruns.Get(ctx, p.ID); err != nil || len(e.cache.Keys()) != 1 {
		t.Fatalf("Get should cache: %v, %v", err, e.cache.Keys())
	}
	if _, err := e.payruns.Approve(ctx, p.ID, "cfo"); err != nil {
		t.Fatal(err)
	}
	if len(e.cache.Keys()) != 0 {
		t.Error("Approve must invalidate the cache")
	}

	e.bank.down["ACC-bo"] = true
	n, err := e.payouts.PayApproved(ctx)
	if n != 1 || !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("partial payout = %d, %v", n, err)
	}
	if got, _ := e.payruns.Get(ctx, p.ID); got.Status != "approved" {
		t.Errorf("after a partial payout: %s", got.Status)
	}
	delete(e.bank.down, "ACC-bo")
	if n, err := e.payouts.PayApproved(ctx); n != 1 || err != nil {
		t.Errorf("retry = %d, %v", n, err)
	}
	got, _ := e.payruns.Get(ctx, p.ID)
	if got.Status != "paid" || got.PaidAt == nil || len(e.bank.transfers) != 2 {
		t.Errorf("status %s with %d transfers", got.Status, len(e.bank.transfers))
	}
	if n, _ := e.payouts.PayApproved(ctx); n != 0 {
		t.Error("nothing left to pay")
	}
	var names []string
	for _, m := range e.db.Messages() {
		names = append(names, m.Name)
	}
	want := "[payroll.employee_hired payroll.employee_hired payroll.payrun_created payroll.payrun_approved payroll.payrun_paid]"
	if fmt.Sprint(names) != want {
		t.Errorf("outbox = %v", names)
	}
}

func TestErrors(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	if _, err := e.payruns.Approve(ctx, "prun_missing", "cfo"); !errs.Is(err, errs.KindNotFound) {
		t.Errorf("missing = %v", err)
	}
	if _, err := e.payruns.Create(ctx, "2026-12"); errs.Code(err) != "no_employees" {
		t.Errorf("empty payroll = %v", err)
	}
}
