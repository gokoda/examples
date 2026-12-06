package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"

	"github.com/gokoda/examples/payroll/events"
)

var now = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

func hire(t *testing.T, name string, salary int64) *Employee {
	t.Helper()
	e, err := Hire(name, name+"@example.com", money.New(salary, "SLE"), "ACC-"+name, now)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestHire(t *testing.T) {
	e := hire(t, "ada", 1_000_00)
	if e.ID[:4] != "emp_" || e.Salary() != money.New(1_000_00, "SLE") {
		t.Errorf("employee = %+v", e)
	}
	evs := e.PullEvents()
	if len(evs) != 1 || evs[0].Event.(events.EmployeeHired).EmployeeID != e.ID {
		t.Errorf("events = %+v", evs)
	}
	_, err := Hire(" ", "nope", money.New(0, "SLE"), "", now)
	if !errs.Is(err, errs.KindInvalid) {
		t.Fatalf("err = %v", err)
	}
	for _, field := range []string{"name", "email", "salary", "bank_account"} {
		if !strings.Contains(errs.Message(err), field) {
			t.Errorf("violations %q miss %s", errs.Message(err), field)
		}
	}
}

func TestPayRunLifecycle(t *testing.T) {
	a, b := hire(t, "ada", 1_000_00), hire(t, "bo", 2_000_00)
	p, err := NewPayRun("2026-12", []*Employee{a, b}, money.Percent(15), now)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != StatusDraft || len(p.Payslips) != 2 || p.Total() != money.New(2_550_00, "SLE") {
		t.Fatalf("pay run = %+v total %v", p, p.Total())
	}
	if s := p.Payslips[0]; s.Tax != money.New(150_00, "SLE") || s.Net != money.New(850_00, "SLE") {
		t.Errorf("payslip = %+v", s)
	}
	if err := p.RecordTransfer(p.Payslips[0].ID, "tr_1", now); !errs.Is(err, errs.KindPrecondition) {
		t.Errorf("paying a draft = %v", err)
	}
	if err := p.Approve("cfo", now); err != nil {
		t.Fatal(err)
	}
	if err := p.Approve("cfo", now); errs.Code(err) != "not_draft" {
		t.Errorf("second approve = %v", err)
	}
	_ = p.RecordTransfer(p.Payslips[0].ID, "tr_1", now)
	if p.Status != StatusApproved || len(p.Unpaid()) != 1 {
		t.Error("one of two paid")
	}
	if err := p.RecordTransfer("slip_x", "tr", now); !errs.Is(err, errs.KindNotFound) {
		t.Error("unknown payslip")
	}
	_ = p.RecordTransfer(p.Payslips[1].ID, "tr_2", now)
	if p.Status != StatusPaid || p.PaidAt == nil {
		t.Error("all paid → paid")
	}
	var names []string
	for _, ev := range p.PullEvents() {
		names = append(names, ev.Name)
	}
	if len(names) != 3 || names[2] != "payroll.payrun_paid" {
		t.Errorf("events = %v", names)
	}
}

func TestPayRunRules(t *testing.T) {
	if _, err := NewPayRun("December", []*Employee{hire(t, "a", 1)}, 0, now); errs.Code(err) != "invalid_period" {
		t.Errorf("period: %v", err)
	}
	if _, err := NewPayRun("2026-12", nil, 0, now); errs.Code(err) != "no_employees" {
		t.Errorf("empty: %v", err)
	}
	usd, _ := Hire("u", "u@example.com", money.New(100, "USD"), "ACC", now)
	if _, err := NewPayRun("2026-12", []*Employee{hire(t, "a", 100), usd}, 0, now); errs.Code(err) != "mixed_currencies" {
		t.Errorf("currencies: %v", err)
	}
}

func TestPayRunJSONRoundTrip(t *testing.T) {
	p, _ := NewPayRun("2026-12", []*Employee{hire(t, "ada", 1_000_00)}, money.Percent(10), now)
	b, _ := json.Marshal(p)
	var back PayRun
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != p.ID || back.Payslips[0].Net != p.Payslips[0].Net {
		t.Errorf("round trip = %s", b)
	}
	var _ ddd.Aggregate = &back
}
