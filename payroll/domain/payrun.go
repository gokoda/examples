package domain

import (
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"

	"github.com/gokoda/examples/payroll/events"
)

// Pay run statuses.
const (
	StatusDraft    = "draft"
	StatusApproved = "approved"
	StatusPaid     = "paid"
)

// PayRun is one month's pay for every employee: draft → approved → paid.
type PayRun struct {
	ddd.Root
	Period     string     `json:"period"` // YYYY-MM
	Status     string     `json:"status"`
	Currency   string     `json:"currency"`
	TotalMinor int64      `json:"total_minor"` // sum of net pay
	Payslips   []Payslip  `json:"payslips"`    // stored as jsonb: payslips only change with their pay run
	CreatedAt  time.Time  `json:"created_at"`
	ApprovedBy string     `json:"approved_by,omitempty"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`
	PaidAt     *time.Time `json:"paid_at,omitempty"`
}

// Payslip is one employee's pay within a pay run.
type Payslip struct {
	ID          string       `json:"id"`
	EmployeeID  string       `json:"employee_id"`
	BankAccount string       `json:"bank_account"`
	Gross       money.Amount `json:"gross"`
	Tax         money.Amount `json:"tax"`
	Net         money.Amount `json:"net"`
	TransferID  string       `json:"transfer_id,omitempty"` // set once paid
}

// AggregateType names the aggregate in event metadata.
func (*PayRun) AggregateType() string { return "PayRun" }

// Total returns the net total.
func (p *PayRun) Total() money.Amount { return money.New(p.TotalMinor, p.Currency) }

// NewPayRun calculates a draft pay run for period: one payslip per
// employee, with tax withheld at taxRate. Employees must share a currency.
func NewPayRun(period string, employees []*Employee, taxRate money.BasisPoints, now time.Time) (*PayRun, error) {
	if _, err := time.Parse("2006-01", period); err != nil {
		return nil, errs.Invalid("period must look like 2026-12").WithCode("invalid_period")
	}
	if len(employees) == 0 {
		return nil, errs.Precondition("there is nobody on the payroll").WithCode("no_employees")
	}
	p := &PayRun{Period: period, Status: StatusDraft, Currency: employees[0].Currency, CreatedAt: now.UTC()}
	p.ID = ids.New("prun")
	total := money.Zero(p.Currency)
	for _, e := range employees {
		gross := e.Salary()
		tax := gross.Apply(taxRate)
		net, err := gross.Sub(tax)
		if err != nil {
			return nil, err
		}
		if total, err = total.Add(net); err != nil {
			return nil, errs.Precondition("employees are paid in more than one currency").WithCode("mixed_currencies")
		}
		p.Payslips = append(p.Payslips, Payslip{
			ID: ids.New("slip"), EmployeeID: e.ID, BankAccount: e.BankAccount, Gross: gross, Tax: tax, Net: net,
		})
	}
	p.TotalMinor = total.Minor()
	p.Record(events.PayRunCreated{PayRunID: p.ID, Period: period, Payslips: len(p.Payslips), Total: total})
	return p, nil
}

// Approve releases a draft pay run for payment.
func (p *PayRun) Approve(by string, now time.Time) error {
	if err := ddd.Rule(p.Status == StatusDraft, "not_draft", "pay run %s is %s; only drafts can be approved", p.ID, p.Status); err != nil {
		return err
	}
	if by == "" {
		return errs.Invalid("approver is required")
	}
	at := now.UTC()
	p.Status, p.ApprovedBy, p.ApprovedAt = StatusApproved, by, &at
	p.Record(events.PayRunApproved{PayRunID: p.ID, ApprovedBy: by, ApprovedAt: at})
	return nil
}

// Unpaid returns the payslips still waiting for a transfer.
func (p *PayRun) Unpaid() []Payslip {
	var out []Payslip
	for _, s := range p.Payslips {
		if s.TransferID == "" {
			out = append(out, s)
		}
	}
	return out
}

// RecordTransfer notes that payslipID was paid by transferID, and marks the
// pay run paid once every payslip has been.
func (p *PayRun) RecordTransfer(payslipID, transferID string, now time.Time) error {
	if err := ddd.Rule(p.Status == StatusApproved, "not_approved", "pay run %s is %s; only approved runs are paid", p.ID, p.Status); err != nil {
		return err
	}
	found := false
	for i := range p.Payslips {
		if p.Payslips[i].ID == payslipID {
			p.Payslips[i].TransferID, found = transferID, true
		}
	}
	if !found {
		return errs.NotFound("payslip %s is not in pay run %s", payslipID, p.ID)
	}
	if len(p.Unpaid()) == 0 {
		at := now.UTC()
		p.Status, p.PaidAt = StatusPaid, &at
		p.Record(events.PayRunPaid{PayRunID: p.ID, Period: p.Period, PaidAt: at})
	}
	return nil
}
