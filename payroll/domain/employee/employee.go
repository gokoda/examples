// Package employee is someone on the payroll: who they are, what they earn
// each month and where their pay goes.
package employee

import (
	"context"
	"net/mail"
	"strings"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"

	"github.com/gokoda/examples/payroll/events"
)

// IDPrefix starts every employee id ("emp_…").
const IDPrefix = "emp"

// Employee is an aggregate; its state is private, and how it is stored is
// the infrastructure's business (see payroll/infrastructure/records).
type Employee struct {
	ddd.Root
	name        string
	email       string
	salaryMinor int64 // monthly gross, in minor units of currency
	currency    string
	bankAccount string
}

// Spec is what HR enters to hire someone.
type Spec struct {
	Name        string
	Email       string
	Salary      money.Amount
	BankAccount string
}

// Hire validates a new employee and records events.EmployeeHired.
func Hire(s Spec) (*Employee, error) {
	name, email, account := strings.TrimSpace(s.Name), strings.ToLower(strings.TrimSpace(s.Email)), strings.TrimSpace(s.BankAccount)
	var v ddd.Violations
	v.Check(name != "", "name", "is required")
	_, err := mail.ParseAddress(email)
	v.Check(err == nil, "email", "must be an email address")
	v.Check(!s.Salary.IsNegative() && !s.Salary.IsZero(), "salary", "must be positive")
	v.Check(account != "", "bank_account", "is required")
	if err := v.Err(); err != nil {
		return nil, err
	}
	e := &Employee{
		Root: ddd.NewRoot(ids.New(IDPrefix)),
		name: name, email: email, salaryMinor: s.Salary.Minor(), currency: s.Salary.Currency(), bankAccount: account,
	}
	e.Record(events.EmployeeHired{EmployeeID: e.ID(), Name: name, Email: email, Salary: s.Salary, HiredAt: e.CreateTime()})
	return e, nil
}

func (e *Employee) Name() string         { return e.name }
func (e *Employee) Email() string        { return e.email }
func (e *Employee) Salary() money.Amount { return money.New(e.salaryMinor, e.currency) }
func (e *Employee) BankAccount() string  { return e.bankAccount }
func (e *Employee) HiredAt() time.Time   { return e.CreateTime() }

// Repository is the port infrastructure implements.
type Repository interface {
	// Save inserts or updates e, with its events, in one transaction. A
	// taken email is an errs.KindConflict error.
	Save(ctx context.Context, e *Employee) error
	// Find returns errs.KindNotFound when no employee has the id.
	Find(ctx context.Context, id any) (*Employee, error)
	// All returns every employee, earliest hired first.
	All(ctx context.Context) ([]*Employee, error)
	// Page returns employees, latest hired first, after a cursor.
	Page(ctx context.Context, after string, limit int) (items []*Employee, next string, err error)
}
