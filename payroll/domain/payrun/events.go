package payrun

import (
	"time"

	"github.com/gokoda/core/money"
)

// Created is recorded when a draft pay run is calculated.
type Created struct {
	PayRunID string
	Period   string
	Payslips int
	Total    money.Amount
}

func (Created) EventName() string { return "payroll.payrun_created" }

// Approved is recorded when a pay run is approved for payment.
type Approved struct {
	PayRunID   string
	ApprovedBy string
	ApprovedAt time.Time
}

func (Approved) EventName() string { return "payroll.payrun_approved" }

// Paid is recorded when every payslip of a pay run has been paid.
type Paid struct {
	PayRunID string
	Period   string
	PaidAt   time.Time
}

func (Paid) EventName() string { return "payroll.payrun_paid" }
