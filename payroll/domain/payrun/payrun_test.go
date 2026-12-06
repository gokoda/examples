package payrun

import (
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"

	"github.com/gokoda/examples/payroll/domain/employee"
)

func hire(t *testing.T, name string, minor int64, currency string) *employee.Employee {
	t.Helper()
	e, err := employee.Hire(employee.Spec{Name: name, Email: name + "@example.com", Salary: money.New(minor, currency), BankAccount: "ACC-" + name})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestLifecycle(t *testing.T) {
	staff := []*employee.Employee{hire(t, "ada", 1_000_00, "SLE"), hire(t, "bo", 2_000_00, "SLE")}
	p, err := Calculate("2026-12", staff, money.Percent(15))
	if err != nil {
		t.Fatal(err)
	}
	if p.Status() != StatusDraft || len(p.Payslips()) != 2 || p.Total() != money.New(2_550_00, "SLE") {
		t.Fatalf("draft = %s, %d payslips, total %v", p.Status(), len(p.Payslips()), p.Total())
	}
	if s := p.Payslips()[0]; s.Tax != money.New(150_00, "SLE") || s.Net != money.New(850_00, "SLE") {
		t.Errorf("payslip = %+v", s)
	}
	p.Payslips()[0].TransferID = "outside"
	if p.Payslips()[0].TransferID != "" {
		t.Error("Payslips must return a copy")
	}
	slips := p.Payslips()
	if err := p.RecordTransfer(slips[0].ID, "tr_1"); errs.Code(err) != "not_approved" {
		t.Errorf("paying a draft = %v", err)
	}
	if err := p.Approve("cfo"); err != nil {
		t.Fatal(err)
	}
	if err := p.Approve("cfo"); errs.Code(err) != "not_draft" {
		t.Errorf("approving twice = %v", err)
	}
	_ = p.RecordTransfer(slips[0].ID, "tr_1")
	if p.Status() != StatusApproved || len(p.Unpaid()) != 1 {
		t.Error("one of two paid")
	}
	if err := p.RecordTransfer("slip_x", "tr"); !errs.Is(err, errs.KindNotFound) {
		t.Error("unknown payslip")
	}
	_ = p.RecordTransfer(slips[1].ID, "tr_2")
	if p.Status() != StatusPaid || p.PaidAt() == nil {
		t.Error("all paid → paid")
	}
	var names []string
	for _, e := range p.PullEvents() {
		names = append(names, e.Name)
	}
	if len(names) != 3 || names[2] != "payroll.payrun_paid" {
		t.Errorf("events = %v", names)
	}
}

func TestRules(t *testing.T) {
	if _, err := Calculate("December", []*employee.Employee{hire(t, "a", 1, "SLE")}, 0); errs.Code(err) != "invalid_period" {
		t.Errorf("period: %v", err)
	}
	if _, err := Calculate("2026-12", nil, 0); errs.Code(err) != "no_employees" {
		t.Errorf("empty: %v", err)
	}
	if _, err := Calculate("2026-12", []*employee.Employee{hire(t, "a", 100, "SLE"), hire(t, "u", 100, "USD")}, 0); errs.Code(err) != "mixed_currencies" {
		t.Errorf("currencies: %v", err)
	}
}
