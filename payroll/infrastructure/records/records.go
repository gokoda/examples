// Package records is payroll's persistence shape: one record per table,
// stored by porm. The domain packages know nothing of it; porm copies
// between each aggregate and its record by field name (see porm.Via), and
// the record's tags and table name decide the schema AutoMigrate builds.
package records

import (
	"time"

	"github.com/gokoda/core/money"
	"github.com/gokoda/porm"
)

// Employee is a row of employees, the record of employee.Employee.
type Employee struct {
	porm.Aggregate
	Name        string
	Email       string `db:",unique"`
	SalaryMinor int64
	Currency    string
	BankAccount string
}

func (Employee) TableName() string { return "employees" }

// PayRun is a row of pay_runs, the record of payrun.PayRun.
type PayRun struct {
	porm.Aggregate
	Period     string `db:",unique"` // one run per month
	Status     string
	Currency   string
	TotalMinor int64
	Payslips   []Payslip // jsonb: payslips only change with their run
	ApprovedBy string
	ApprovedAt *time.Time
	PaidAt     *time.Time
}

func (PayRun) TableName() string { return "pay_runs" }

// Payslip is one element of pay_runs.payslips, the record of
// payrun.Payslip; its json names are the stored keys.
type Payslip struct {
	ID          string       `json:"id"`
	EmployeeID  string       `json:"employee_id"`
	BankAccount string       `json:"bank_account"`
	Gross       money.Amount `json:"gross"`
	Tax         money.Amount `json:"tax"`
	Net         money.Amount `json:"net"`
	TransferID  string       `json:"transfer_id,omitempty"`
}
