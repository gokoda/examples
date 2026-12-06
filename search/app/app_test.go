package app

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/gokoda/core/errs"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
)

type fakePayroll struct {
	payrollv1.PayrollServiceClient
	down bool
}

func (f *fakePayroll) GetPayRun(_ context.Context, req *payrollv1.GetPayRunRequest, _ ...grpc.CallOption) (*payrollv1.GetPayRunResponse, error) {
	if f.down {
		return nil, status.Error(codes.Unavailable, "payroll is down")
	}
	m := func(n int64) *payrollv1.Money { return &payrollv1.Money{Minor: n, Currency: "SLE"} }
	return &payrollv1.GetPayRunResponse{PayRun: &payrollv1.PayRun{Id: req.GetId(), Period: "2026-12", Status: "paid", Payslips: []*payrollv1.Payslip{
		{Id: "slip_1", EmployeeId: "emp_1", Gross: m(100), Tax: m(15), Net: m(85), TransferId: "tr_1"},
		{Id: "slip_2", EmployeeId: "emp_1", Gross: m(200), Tax: m(30), Net: m(170)},
	}}}, nil
}

func (f *fakePayroll) GetEmployee(_ context.Context, req *payrollv1.GetEmployeeRequest, _ ...grpc.CallOption) (*payrollv1.GetEmployeeResponse, error) {
	return &payrollv1.GetEmployeeResponse{Employee: &payrollv1.Employee{Id: req.GetId(), Name: "Ada", Email: "ada@example.com"}}, nil
}

type memIndex map[string]Payslip

func (m memIndex) Put(_ context.Context, p Payslip) error { m[p.ID] = p; return nil }
func (m memIndex) Search(context.Context, Query) (Page, error) {
	return Page{}, nil
}

func TestProject(t *testing.T) {
	idx, payroll := memIndex{}, &fakePayroll{}
	p := &Projector{Payroll: payroll, Index: idx}
	if err := p.Project(context.Background(), "prun_1"); err != nil {
		t.Fatal(err)
	}
	if len(idx) != 2 || idx["slip_1"].EmployeeName != "Ada" || idx["slip_1"].Net != 85 || idx["slip_1"].TransferID != "tr_1" || idx["slip_2"].PayRunID != "prun_1" {
		t.Errorf("indexed = %+v", idx)
	}
	payroll.down = true
	if err := p.Project(context.Background(), "prun_1"); !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("payroll down = %v; the consumer retries unavailable errors", err)
	}
}
