package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/event"
	"github.com/gokoda/core/money"
	"github.com/gokoda/plug/redis/memredis"
	"github.com/gokoda/porm/memdb"

	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/events"
)

// fakeBank pays everything except accounts in fail, and is idempotent by key.
type fakeBank struct {
	mu        sync.Mutex
	transfers map[string]string // key → transfer ID
	fail      map[string]bool
}

func (b *fakeBank) Transfer(_ context.Context, key, account string, _ money.Amount) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail[account] {
		return "", errs.Unavailable("bank down for %s", account)
	}
	if id, ok := b.transfers[key]; ok {
		return id, nil
	}
	id := fmt.Sprintf("tr_%d", len(b.transfers)+1)
	b.transfers[key] = id
	return id, nil
}

func setup(t *testing.T) (*Service, *memdb.DB, *memredis.Store) {
	t.Helper()
	db, store := memdb.New(), memredis.New()
	s := New(db, memdb.Repo[domain.Employee](db), memdb.Repo[domain.PayRun](db), store, money.Percent(15))
	return s, db, store
}

func hire(t *testing.T, s *Service, name string) *domain.Employee {
	t.Helper()
	e, err := s.Hire(context.Background(), HireInput{Name: name, Email: name + "@example.com", Salary: money.New(1_000_00, "SLE"), BankAccount: "ACC-" + name})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestHireAndList(t *testing.T) {
	s, db, _ := setup(t)
	ctx := context.Background()
	for i := range 5 {
		hire(t, s, fmt.Sprintf("e%d", i))
		time.Sleep(time.Millisecond) // distinct hired_at
	}
	_, err := s.Hire(ctx, HireInput{Name: "dup", Email: "E0@example.com", Salary: money.New(1, "SLE"), BankAccount: "x"})
	if errs.Code(err) != "email_taken" {
		t.Errorf("duplicate email = %v", err)
	}
	page, err := s.Employees(ctx, "", 3)
	if err != nil || len(page.Items) != 3 || page.Items[0].Name != "e4" || page.Next == "" {
		t.Fatalf("page 1 = %+v, %v", page, err)
	}
	page, _ = s.Employees(ctx, page.Next, 3)
	if len(page.Items) != 2 || page.Next != "" {
		t.Errorf("page 2 = %d items, next %q", len(page.Items), page.Next)
	}
	if n := len(db.Messages()); n != 5 {
		t.Errorf("outbox has %d messages, want 5 employee_hired", n)
	}
}

func TestPayRunFlow(t *testing.T) {
	s, db, store := setup(t)
	ctx := context.Background()
	hire(t, s, "ada")
	hire(t, s, "bo")

	p, err := s.CreatePayRun(ctx, "2026-12")
	if err != nil || p.Total() != money.New(1_700_00, "SLE") {
		t.Fatalf("create = %+v, %v", p, err)
	}
	if _, err := s.CreatePayRun(ctx, "2026-12"); errs.Code(err) != "payrun_exists" {
		t.Errorf("second run for the period = %v", err)
	}

	if _, err := s.PayRun(ctx, p.ID); err != nil || len(store.Keys()) != 1 {
		t.Fatalf("PayRun should cache: %v, keys %v", err, store.Keys())
	}
	if _, err := s.Approve(ctx, p.ID, "cfo"); err != nil {
		t.Fatal(err)
	}
	if len(store.Keys()) != 0 {
		t.Error("Approve must invalidate the cache")
	}

	bank := &fakeBank{transfers: map[string]string{}, fail: map[string]bool{"ACC-bo": true}}
	n, err := s.PayApproved(ctx, bank)
	if n != 1 || !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("partial payout = %d, %v", n, err)
	}
	if got, _ := s.PayRun(ctx, p.ID); got.Status != domain.StatusApproved || len(got.Unpaid()) != 1 {
		t.Errorf("after a partial payout: %s, %d unpaid", got.Status, len(got.Unpaid()))
	}

	bank.fail = nil
	if n, err := s.PayApproved(ctx, bank); n != 1 || err != nil {
		t.Errorf("retry payout = %d, %v", n, err)
	}
	got, _ := s.PayRun(ctx, p.ID)
	if got.Status != domain.StatusPaid || len(bank.transfers) != 2 {
		t.Errorf("status %s with %d transfers", got.Status, len(bank.transfers))
	}
	if n, _ := s.PayApproved(ctx, bank); n != 0 {
		t.Error("nothing left to pay")
	}

	var names []string
	for _, m := range db.Messages() {
		names = append(names, m.Name)
	}
	want := []string{"payroll.employee_hired", "payroll.employee_hired", "payroll.payrun_created", "payroll.payrun_approved", "payroll.payrun_paid"}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Errorf("outbox = %v", names)
	}
	paid, err := event.Unmarshal[events.PayRunPaid](db.Messages()[4])
	if err != nil || paid.PayRunID != p.ID || db.Messages()[4].Key != p.ID {
		t.Errorf("paid event = %+v, %v", paid, err)
	}
}

func TestApproveErrors(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	if _, err := s.Approve(ctx, "prun_missing", "cfo"); !errs.Is(err, errs.KindNotFound) {
		t.Errorf("missing = %v", err)
	}
	if _, err := s.CreatePayRun(ctx, "2026-12"); errs.Code(err) != "no_employees" {
		t.Errorf("empty payroll = %v", err)
	}
}
