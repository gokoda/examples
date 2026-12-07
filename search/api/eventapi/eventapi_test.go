package eventapi

import (
	"errors"
	"testing"

	"github.com/gokoda/plug/events"

	"github.com/gokoda/examples/gen/payroll/v1"
)

func TestDecodeKeepsPayRunEvents(t *testing.T) {
	for _, m := range []*payrollv1.PayrollEvent{
		{Event: &payrollv1.PayrollEvent_PayRunCreated{PayRunCreated: &payrollv1.PayRunCreated{PayRunId: "run_1"}}},
		{Event: &payrollv1.PayrollEvent_PayRunApproved{PayRunApproved: &payrollv1.PayRunApproved{PayRunId: "run_1"}}},
		{Event: &payrollv1.PayrollEvent_PayRunPaid{PayRunPaid: &payrollv1.PayRunPaid{PayRunId: "run_1"}}},
	} {
		if e, err := decode(m); err != nil || e != (PayRunChanged{PayRunID: "run_1"}) {
			t.Errorf("decode(%v) = %v, %v", m, e, err)
		}
	}
	hired := &payrollv1.PayrollEvent{Event: &payrollv1.PayrollEvent_EmployeeHired{EmployeeHired: &payrollv1.EmployeeHired{}}}
	if _, err := decode(hired); !errors.Is(err, events.ErrSkip) {
		t.Errorf("employee event: %v, want ErrSkip", err)
	}
}
