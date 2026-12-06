// Package events is the payroll service's public event contract. Other
// services import it to decode what payroll publishes; changing a field's
// meaning breaks them, so add fields rather than change existing ones.
package events

import (
	"time"

	"github.com/gokoda/core/money"
)

// Topic is the Pulsar topic payroll publishes every event to, keyed by
// aggregate ID so each employee's and pay run's events stay in order.
const Topic = "persistent://public/default/payroll-events"

// EmployeeHired is recorded when an employee joins the payroll.
type EmployeeHired struct {
	EmployeeID string       `json:"employee_id"`
	Name       string       `json:"name"`
	Email      string       `json:"email"`
	Salary     money.Amount `json:"salary"`
	HiredAt    time.Time    `json:"hired_at"`
}

func (EmployeeHired) EventName() string { return "payroll.employee_hired" }

// PayRunCreated is recorded when a draft pay run is calculated.
type PayRunCreated struct {
	PayRunID string       `json:"pay_run_id"`
	Period   string       `json:"period"`
	Payslips int          `json:"payslips"`
	Total    money.Amount `json:"total"`
}

func (PayRunCreated) EventName() string { return "payroll.payrun_created" }

// PayRunApproved is recorded when a pay run is approved for payment.
type PayRunApproved struct {
	PayRunID   string    `json:"pay_run_id"`
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
}

func (PayRunApproved) EventName() string { return "payroll.payrun_approved" }

// PayRunPaid is recorded when every payslip of a pay run has been paid.
type PayRunPaid struct {
	PayRunID string    `json:"pay_run_id"`
	Period   string    `json:"period"`
	PaidAt   time.Time `json:"paid_at"`
}

func (PayRunPaid) EventName() string { return "payroll.payrun_paid" }
