package employee

import (
	"time"

	"github.com/gokoda/core/money"
)

// Hired is recorded when an employee joins the payroll.
type Hired struct {
	EmployeeID string
	Name       string
	Email      string
	Salary     money.Amount
	HiredAt    time.Time
}

func (Hired) EventName() string { return "payroll.employee_hired" }
