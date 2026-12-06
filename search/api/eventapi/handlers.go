// Package eventapi handles payroll's events from Pulsar.
package eventapi

import (
	"context"

	"github.com/gokoda/core/event"

	"github.com/gokoda/examples/payroll/events"
	"github.com/gokoda/examples/search/app"
)

// Handlers project every pay run event; Projector is injected.
type Handlers struct {
	Projector *app.Projector
}

// Register routes payroll's pay run events to the projector.
func (h *Handlers) Register(m *event.Mux) {
	event.Handle(m, func(ctx context.Context, e events.PayRunCreated) error { return h.Projector.Project(ctx, e.PayRunID) })
	event.Handle(m, func(ctx context.Context, e events.PayRunApproved) error { return h.Projector.Project(ctx, e.PayRunID) })
	event.Handle(m, func(ctx context.Context, e events.PayRunPaid) error { return h.Projector.Project(ctx, e.PayRunID) })
}
