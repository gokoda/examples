package search

import (
	"context"

	"github.com/gokoda/core/event"
	"github.com/gokoda/core/log"
	"github.com/gokoda/plug/es"
	grpcclient "github.com/gokoda/plug/grpc-client"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/events"
)

// Payslip is the search document for one payslip, denormalised with its
// pay run and employee so a search needs no joins.
type Payslip struct {
	ID           string `json:"id"`
	PayRunID     string `json:"pay_run_id"`
	Period       string `json:"period"`
	Status       string `json:"status"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Email        string `json:"email"`
	Currency     string `json:"currency"`
	Gross        int64  `json:"gross"`
	Tax          int64  `json:"tax"`
	Net          int64  `json:"net"`
	TransferID   string `json:"transfer_id,omitempty"`
}

// Mappings is the payslips index definition.
var Mappings = map[string]any{"mappings": map[string]any{"properties": map[string]any{
	"id":            map[string]any{"type": "keyword"},
	"pay_run_id":    map[string]any{"type": "keyword"},
	"period":        map[string]any{"type": "keyword"},
	"status":        map[string]any{"type": "keyword"},
	"employee_id":   map[string]any{"type": "keyword"},
	"employee_name": map[string]any{"type": "text", "fields": map[string]any{"raw": map[string]any{"type": "keyword"}}},
	"email":         map[string]any{"type": "keyword"},
	"currency":      map[string]any{"type": "keyword"},
	"gross":         map[string]any{"type": "long"},
	"tax":           map[string]any{"type": "long"},
	"net":           map[string]any{"type": "long"},
	"transfer_id":   map[string]any{"type": "keyword"},
}}}

// Projector keeps the payslips index in step with payroll's events. On
// every pay run event it fetches the pay run's current state over gRPC and
// re-indexes its payslips, so handling is idempotent and order doesn't
// matter: redelivered or late events just write the latest state again.
type Projector struct {
	payroll  payrollv1.PayrollServiceClient
	payslips *es.Index[Payslip]
}

// NewProjector returns a projector writing to the "payslips" index.
func NewProjector(payroll payrollv1.PayrollServiceClient, client *es.Client) *Projector {
	return &Projector{payroll: payroll, payslips: es.NewIndex[Payslip](client, "payslips")}
}

// Name, Start and Stop make the projector an app.Component that creates
// its index on start.
func (p *Projector) Name() string                    { return "payslips-index" }
func (p *Projector) Start(ctx context.Context) error { return p.payslips.Ensure(ctx, Mappings) }
func (p *Projector) Stop(context.Context) error      { return nil }

// Mux routes payroll's events to the projector.
func (p *Projector) Mux() *event.Mux {
	m := event.NewMux()
	event.Handle(m, func(ctx context.Context, e events.PayRunCreated) error { return p.project(ctx, e.PayRunID) })
	event.Handle(m, func(ctx context.Context, e events.PayRunApproved) error { return p.project(ctx, e.PayRunID) })
	event.Handle(m, func(ctx context.Context, e events.PayRunPaid) error { return p.project(ctx, e.PayRunID) })
	return m
}

func (p *Projector) project(ctx context.Context, payRunID string) error {
	res, err := p.payroll.GetPayRun(ctx, &payrollv1.GetPayRunRequest{Id: payRunID})
	if err != nil {
		return grpcclient.Error(err) // Unavailable → retried by the consumer
	}
	run := res.GetPayRun()
	names := map[string]*payrollv1.Employee{}
	for _, s := range run.GetPayslips() {
		e, ok := names[s.GetEmployeeId()]
		if !ok {
			r, err := p.payroll.GetEmployee(ctx, &payrollv1.GetEmployeeRequest{Id: s.GetEmployeeId()})
			if err != nil {
				return grpcclient.Error(err)
			}
			e = r.GetEmployee()
			names[s.GetEmployeeId()] = e
		}
		doc := Payslip{
			ID: s.GetId(), PayRunID: run.GetId(), Period: run.GetPeriod(), Status: run.GetStatus(),
			EmployeeID: e.GetId(), EmployeeName: e.GetName(), Email: e.GetEmail(),
			Currency: s.GetNet().GetCurrency(), Gross: s.GetGross().GetMinor(), Tax: s.GetTax().GetMinor(), Net: s.GetNet().GetMinor(),
			TransferID: s.GetTransferId(),
		}
		if err := p.payslips.Put(ctx, doc.ID, doc); err != nil {
			return err
		}
	}
	log.Info(ctx, "indexed pay run", "pay_run", run.GetId(), "status", run.GetStatus(), "payslips", len(run.GetPayslips()))
	return nil
}
