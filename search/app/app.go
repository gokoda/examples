// Package app is the search service's use-case layer: projecting payroll's
// pay runs into searchable payslips, and searching them.
package app

import (
	"context"

	"github.com/gokoda/core/log"
	grpcclient "github.com/gokoda/plug/grpc-client"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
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

// Query filters a payslip search; empty fields match everything.
type Query struct {
	Text       string // employee name
	EmployeeID string
	Period     string
	Status     string
	Limit      int
	After      string // the previous page's Next
}

// Page is one page of results.
type Page struct {
	Total int64     `json:"total"`
	Items []Payslip `json:"items"`
	Next  string    `json:"next,omitempty"`
}

// Index is the port the search engine implements.
type Index interface {
	Put(ctx context.Context, p Payslip) error
	Search(ctx context.Context, q Query) (Page, error)
}

// Projector keeps the index in step with payroll. On every pay run event
// it fetches the pay run's current state over gRPC and re-indexes its
// payslips, so it is idempotent and order doesn't matter: redelivered or
// late events just write the latest state again.
type Projector struct {
	Payroll payrollv1.PayrollServiceClient
	Index   Index
}

// Project re-indexes one pay run.
func (p *Projector) Project(ctx context.Context, payRunID string) error {
	res, err := p.Payroll.GetPayRun(ctx, &payrollv1.GetPayRunRequest{Id: payRunID})
	if err != nil {
		return grpcclient.Error(err) // unavailable → the consumer retries
	}
	run := res.GetPayRun()
	people := map[string]*payrollv1.Employee{}
	for _, s := range run.GetPayslips() {
		e, ok := people[s.GetEmployeeId()]
		if !ok {
			r, err := p.Payroll.GetEmployee(ctx, &payrollv1.GetEmployeeRequest{Id: s.GetEmployeeId()})
			if err != nil {
				return grpcclient.Error(err)
			}
			e = r.GetEmployee()
			people[s.GetEmployeeId()] = e
		}
		doc := Payslip{
			ID: s.GetId(), PayRunID: run.GetId(), Period: run.GetPeriod(), Status: run.GetStatus(),
			EmployeeID: e.GetId(), EmployeeName: e.GetName(), Email: e.GetEmail(), Currency: s.GetNet().GetCurrency(),
			Gross: s.GetGross().GetMinor(), Tax: s.GetTax().GetMinor(), Net: s.GetNet().GetMinor(), TransferID: s.GetTransferId(),
		}
		if err := p.Index.Put(ctx, doc); err != nil {
			return err
		}
	}
	log.Info(ctx, "indexed pay run", "pay_run", run.GetId(), "status", run.GetStatus(), "payslips", len(run.GetPayslips()))
	return nil
}
