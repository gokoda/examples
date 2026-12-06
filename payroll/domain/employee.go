// Package domain holds payroll's aggregates: Employee and PayRun. They
// enforce their own rules and record events; they know nothing about
// databases, brokers or HTTP.
package domain

import (
	"net/mail"
	"strings"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"

	"github.com/gokoda/examples/payroll/events"
)

// Employee is someone on the payroll.
type Employee struct {
	ddd.Root
	Name        string    `json:"name"`
	Email       string    `db:"email,unique" json:"email"`
	SalaryMinor int64     `json:"salary_minor"` // monthly gross, in minor units of Currency
	Currency    string    `json:"currency"`
	BankAccount string    `json:"bank_account"`
	HiredAt     time.Time `json:"hired_at"`
}

// AggregateType names the aggregate in event metadata.
func (*Employee) AggregateType() string { return "Employee" }

// Salary returns the monthly gross salary.
func (e *Employee) Salary() money.Amount { return money.New(e.SalaryMinor, e.Currency) }

// Hire validates a new employee and records EmployeeHired.
func Hire(name, email string, salary money.Amount, bankAccount string, now time.Time) (*Employee, error) {
	name, email, bankAccount = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(bankAccount)
	var v ddd.Violations
	v.Check(name != "", "name", "is required")
	_, err := mail.ParseAddress(email)
	v.Check(err == nil, "email", "must be an email address")
	v.Check(!salary.IsNegative() && !salary.IsZero(), "salary", "must be positive")
	v.Check(bankAccount != "", "bank_account", "is required")
	if err := v.Err(); err != nil {
		return nil, err
	}
	e := &Employee{
		Name: name, Email: email, SalaryMinor: salary.Minor(), Currency: salary.Currency(),
		BankAccount: bankAccount, HiredAt: now.UTC(),
	}
	e.ID = ids.New("emp")
	e.Record(events.EmployeeHired{EmployeeID: e.ID, Name: name, Email: email, Salary: salary, HiredAt: e.HiredAt})
	return e, nil
}
