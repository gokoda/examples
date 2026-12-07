// Package views are the read models payroll's APIs return and its cache
// stores: plain data built from the aggregates.
package views

import (
	"time"

	"github.com/gokoda/core/money"

	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
)

// Employee is an employee as clients see them.
type Employee struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Email       string       `json:"email"`
	Salary      money.Amount `json:"salary"`
	BankAccount string       `json:"bank_account"`
	HiredAt     time.Time    `json:"hired_at"`
}

// FromEmployee builds the view.
func FromEmployee(e *employee.Employee) Employee {
	return Employee{ID: e.ID(), Name: e.Name(), Email: e.Email(), Salary: e.Salary(), BankAccount: e.BankAccount(), HiredAt: e.HiredAt()}
}

// PayRun is a pay run as clients see it.
type PayRun struct {
	ID         string       `json:"id"`
	Version    int64        `json:"version"`
	Period     string       `json:"period"`
	Status     string       `json:"status"`
	Total      money.Amount `json:"total"`
	Payslips   []Payslip    `json:"payslips"`
	CreatedAt  time.Time    `json:"created_at"`
	ApprovedBy string       `json:"approved_by,omitempty"`
	ApprovedAt *time.Time   `json:"approved_at,omitempty"`
	PaidAt     *time.Time   `json:"paid_at,omitempty"`
}

// Payslip is one employee's pay in a pay run, as clients see it.
type Payslip struct {
	ID          string       `json:"id"`
	EmployeeID  string       `json:"employee_id"`
	BankAccount string       `json:"bank_account"`
	Gross       money.Amount `json:"gross"`
	Tax         money.Amount `json:"tax"`
	Net         money.Amount `json:"net"`
	TransferID  string       `json:"transfer_id,omitempty"`
}

// FromPayRun builds the view.
func FromPayRun(p *payrun.PayRun) PayRun {
	v := PayRun{
		ID: p.ID(), Version: p.Version(), Period: p.Period(), Status: string(p.Status()), Total: p.Total(),
		CreatedAt: p.CreateTime(), ApprovedBy: p.ApprovedBy(), ApprovedAt: p.ApprovedAt(), PaidAt: p.PaidAt(),
	}
	for _, s := range p.Payslips() {
		v.Payslips = append(v.Payslips, Payslip(s))
	}
	return v
}
