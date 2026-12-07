// Package eventapi is what payroll publishes: every event goes to Topic as
// a payroll.v1.PayrollEvent (proto/payroll/v1/events.proto), which is the
// contract other services rely on. The domain events stay plain structs;
// encode is the only place that knows the wire format.
package eventapi

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/core/money"
	"github.com/gokoda/plug/events"

	"github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
)

// Topic is the Pulsar topic payroll publishes every event to, keyed by
// aggregate ID so each employee's and pay run's events stay in order.
const Topic = "persistent://public/default/payroll-events"

// Module declares the topic and the events on it. porm encodes them into
// the outbox and the Pulsar publisher sends them there.
func Module() gokoda.Module {
	return events.Module(
		events.Topic(Topic, events.Proto(encode, nil),
			employee.Hired{},
			payrun.Created{}, payrun.Approved{}, payrun.Paid{},
		),
	)
}

// encode turns a domain event into the topic's envelope.
func encode(e ddd.Event) (*payrollv1.PayrollEvent, error) {
	switch e := e.(type) {
	case employee.Hired:
		return &payrollv1.PayrollEvent{Event: &payrollv1.PayrollEvent_EmployeeHired{EmployeeHired: &payrollv1.EmployeeHired{
			EmployeeId: e.EmployeeID, Name: e.Name, Email: e.Email, Salary: toMoney(e.Salary), HiredAt: timestamppb.New(e.HiredAt),
		}}}, nil
	case payrun.Created:
		return &payrollv1.PayrollEvent{Event: &payrollv1.PayrollEvent_PayRunCreated{PayRunCreated: &payrollv1.PayRunCreated{
			PayRunId: e.PayRunID, Period: e.Period, Payslips: int32(e.Payslips), Total: toMoney(e.Total),
		}}}, nil
	case payrun.Approved:
		return &payrollv1.PayrollEvent{Event: &payrollv1.PayrollEvent_PayRunApproved{PayRunApproved: &payrollv1.PayRunApproved{
			PayRunId: e.PayRunID, ApprovedBy: e.ApprovedBy, ApprovedAt: timestamppb.New(e.ApprovedAt),
		}}}, nil
	case payrun.Paid:
		return &payrollv1.PayrollEvent{Event: &payrollv1.PayrollEvent_PayRunPaid{PayRunPaid: &payrollv1.PayRunPaid{
			PayRunId: e.PayRunID, Period: e.Period, PaidAt: timestamppb.New(e.PaidAt),
		}}}, nil
	}
	return nil, events.ErrSkip
}

func toMoney(a money.Amount) *payrollv1.Money {
	return &payrollv1.Money{Minor: a.Minor(), Currency: a.Currency()}
}
