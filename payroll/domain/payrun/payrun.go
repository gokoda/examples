// Package payrun is one month's pay for everyone on the payroll. A pay run
// is calculated as a draft, approved by finance, then paid payslip by
// payslip through the bank.
package payrun

import (
	"context"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"

	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/events"
)

// IDPrefix starts every pay run id ("prun_…").
const IDPrefix = "prun"

// Status of a pay run: draft → approved → paid.
type Status string

const (
	StatusDraft    Status = "draft"
	StatusApproved Status = "approved"
	StatusPaid     Status = "paid"
)

// PayRun is an aggregate; its state is private and porm stores it as is
// (payslips go to a jsonb column, since they only change with their run).
type PayRun struct {
	ddd.Root
	period     string `db:",unique"` // YYYY-MM; one run per month
	status     Status
	currency   string
	totalMinor int64 // sum of net pay
	payslips   []Payslip
	approvedBy string
	approvedAt *time.Time
	paidAt     *time.Time
}

// Payslip is one employee's pay in a pay run: a value object.
type Payslip struct {
	ID          string       `json:"id"`
	EmployeeID  string       `json:"employee_id"`
	BankAccount string       `json:"bank_account"`
	Gross       money.Amount `json:"gross"`
	Tax         money.Amount `json:"tax"`
	Net         money.Amount `json:"net"`
	TransferID  string       `json:"transfer_id,omitempty"` // set once paid
}

// Calculate makes a draft pay run for period: one payslip per employee,
// with tax withheld at taxRate. Employees must share a currency.
func Calculate(period string, staff []*employee.Employee, taxRate money.BasisPoints) (*PayRun, error) {
	if _, err := time.Parse("2006-01", period); err != nil {
		return nil, errs.Invalid("period must look like 2026-12").WithCode("invalid_period")
	}
	if len(staff) == 0 {
		return nil, errs.Precondition("there is nobody on the payroll").WithCode("no_employees")
	}
	p := &PayRun{Root: ddd.NewRoot(ids.New(IDPrefix)), period: period, status: StatusDraft, currency: staff[0].Salary().Currency()}
	total := money.Zero(p.currency)
	for _, e := range staff {
		gross := e.Salary()
		tax := gross.Apply(taxRate)
		net, _ := gross.Sub(tax)
		var err error
		if total, err = total.Add(net); err != nil {
			return nil, errs.Precondition("employees are paid in more than one currency").WithCode("mixed_currencies")
		}
		p.payslips = append(p.payslips, Payslip{
			ID: ids.New("slip"), EmployeeID: e.ID(), BankAccount: e.BankAccount(), Gross: gross, Tax: tax, Net: net,
		})
	}
	p.totalMinor = total.Minor()
	p.Record(events.PayRunCreated{PayRunID: p.ID(), Period: period, Payslips: len(p.payslips), Total: total})
	return p, nil
}

func (p *PayRun) Period() string         { return p.period }
func (p *PayRun) Status() Status         { return p.status }
func (p *PayRun) Total() money.Amount    { return money.New(p.totalMinor, p.currency) }
func (p *PayRun) Payslips() []Payslip    { return append([]Payslip(nil), p.payslips...) }
func (p *PayRun) ApprovedBy() string     { return p.approvedBy }
func (p *PayRun) ApprovedAt() *time.Time { return p.approvedAt }
func (p *PayRun) PaidAt() *time.Time     { return p.paidAt }

// Approve releases a draft for payment.
func (p *PayRun) Approve(by string) error {
	if err := ddd.Rule(p.status == StatusDraft, "not_draft", "pay run %s is %s; only drafts can be approved", p.ID(), p.status); err != nil {
		return err
	}
	if by == "" {
		return errs.Invalid("approver is required")
	}
	at := time.Now().UTC()
	p.status, p.approvedBy, p.approvedAt = StatusApproved, by, &at
	p.Record(events.PayRunApproved{PayRunID: p.ID(), ApprovedBy: by, ApprovedAt: at})
	return nil
}

// Unpaid returns the payslips still waiting for a transfer.
func (p *PayRun) Unpaid() []Payslip {
	var out []Payslip
	for _, s := range p.payslips {
		if s.TransferID == "" {
			out = append(out, s)
		}
	}
	return out
}

// RecordTransfer notes that a payslip was paid, and marks the run paid
// once every payslip is.
func (p *PayRun) RecordTransfer(payslipID, transferID string) error {
	if err := ddd.Rule(p.status == StatusApproved, "not_approved", "pay run %s is %s; only approved runs are paid", p.ID(), p.status); err != nil {
		return err
	}
	found := false
	for i := range p.payslips {
		if p.payslips[i].ID == payslipID {
			p.payslips[i].TransferID, found = transferID, true
		}
	}
	if !found {
		return errs.NotFound("payslip %s is not in pay run %s", payslipID, p.ID())
	}
	if len(p.Unpaid()) == 0 {
		at := time.Now().UTC()
		p.status, p.paidAt = StatusPaid, &at
		p.Record(events.PayRunPaid{PayRunID: p.ID(), Period: p.period, PaidAt: at})
	}
	return nil
}

// Repository is the port infrastructure implements.
type Repository interface {
	// Save inserts or updates p, with its events, in one transaction. A
	// concurrent change is an errs.KindConflict error (code version_conflict);
	// a second run for a period is one too.
	Save(ctx context.Context, p *PayRun) error
	// Find returns errs.KindNotFound when no pay run has the id.
	Find(ctx context.Context, id any) (*PayRun, error)
	// ForPeriod returns errs.KindNotFound when the period has no pay run.
	ForPeriod(ctx context.Context, period string) (*PayRun, error)
	// Approved returns the approved runs, oldest first.
	Approved(ctx context.Context) ([]*PayRun, error)
}

// Bank sends money. Transfers are idempotent by key: repeating a key
// returns the first transfer instead of paying twice.
type Bank interface {
	Transfer(ctx context.Context, key, account string, amount money.Amount) (transferID string, err error)
}
