// Package eventapi is what search consumes: payroll's events topic. It
// decodes payroll's protobuf envelope (proto/payroll/v1/events.proto) into
// search's own event, so search depends on payroll's published contract,
// not on its Go code.
package eventapi

import (
	"context"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/event"
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/plug/events"

	"github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/search/app"
)

// PayrollTopic is where payroll publishes its events.
const PayrollTopic = "persistent://public/default/payroll-events"

// PayRunChanged is search's view of payroll's events: a pay run to index
// again.
type PayRunChanged struct{ PayRunID string }

func (PayRunChanged) EventName() string { return "search.payrun_changed" }

// Module declares payroll's topic and how its messages decode.
func Module() gokoda.Module {
	return events.Module(events.Topic(PayrollTopic, events.Proto(nil, decode)))
}

// decode keeps the pay run events and skips the rest.
func decode(m *payrollv1.PayrollEvent) (ddd.Event, error) {
	switch e := m.Event.(type) {
	case *payrollv1.PayrollEvent_PayRunCreated:
		return PayRunChanged{e.PayRunCreated.PayRunId}, nil
	case *payrollv1.PayrollEvent_PayRunApproved:
		return PayRunChanged{e.PayRunApproved.PayRunId}, nil
	case *payrollv1.PayrollEvent_PayRunPaid:
		return PayRunChanged{e.PayRunPaid.PayRunId}, nil
	}
	return nil, events.ErrSkip
}

// Handlers project pay runs; Projector is injected.
type Handlers struct {
	Projector *app.Projector
}

// Register routes pay run changes to the projector.
func (h *Handlers) Register(m *event.Mux) {
	event.Handle(m, func(ctx context.Context, e PayRunChanged) error { return h.Projector.Project(ctx, e.PayRunID) })
}
