package eventapi

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/money"

	"github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
)

func TestEveryEventHasAnEnvelopeCase(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	for _, e := range []ddd.Event{
		employee.Hired{EmployeeID: "emp_1", Name: "Ada", Salary: money.New(500000, "SLE"), HiredAt: at},
		payrun.Created{PayRunID: "run_1", Period: "2026-12", Payslips: 2, Total: money.New(900000, "SLE")},
		payrun.Approved{PayRunID: "run_1", ApprovedBy: "ada", ApprovedAt: at},
		payrun.Paid{PayRunID: "run_1", Period: "2026-12", PaidAt: at},
	} {
		m, err := encode(e)
		if err != nil || m.Event == nil {
			t.Errorf("%s: %v, %v", e.EventName(), m, err)
		}
	}

	m, _ := encode(payrun.Approved{PayRunID: "run_1", ApprovedBy: "ada", ApprovedAt: at})
	data, _ := proto.Marshal(m)
	var back payrollv1.PayrollEvent
	if err := proto.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	got := back.GetPayRunApproved()
	if got.GetPayRunId() != "run_1" || got.GetApprovedBy() != "ada" || !got.GetApprovedAt().AsTime().Equal(at) {
		t.Errorf("round trip = %v", got)
	}
}
