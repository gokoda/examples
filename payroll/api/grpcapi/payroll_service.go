// Package grpcapi serves payroll to other services (GRPC_SERVER_ADDR).
// Errors are errs errors; grpcserver turns their kinds into status codes
// and grpcclient turns them back on the other side.
package grpcapi

import (
	"context"

	"google.golang.org/grpc"

	"github.com/gokoda/core/money"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/app/services"
	"github.com/gokoda/examples/payroll/app/views"
)

// PayrollService implements payroll.v1.PayrollService. Its fields are
// injected; the embedded Unimplemented server is not.
type PayrollService struct {
	payrollv1.UnimplementedPayrollServiceServer
	Employees *services.EmployeeService
	PayRuns   *services.PayRunService
}

// Register adds the service to the gRPC server.
func (s *PayrollService) Register(r grpc.ServiceRegistrar) {
	payrollv1.RegisterPayrollServiceServer(r, s)
}

func (s *PayrollService) GetEmployee(ctx context.Context, req *payrollv1.GetEmployeeRequest) (*payrollv1.GetEmployeeResponse, error) {
	e, err := s.Employees.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &payrollv1.GetEmployeeResponse{Employee: &payrollv1.Employee{
		Id: e.ID, Name: e.Name, Email: e.Email, Salary: toMoney(e.Salary), BankAccount: e.BankAccount,
	}}, nil
}

func (s *PayrollService) GetPayRun(ctx context.Context, req *payrollv1.GetPayRunRequest) (*payrollv1.GetPayRunResponse, error) {
	p, err := s.PayRuns.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &payrollv1.GetPayRunResponse{PayRun: toPayRun(p)}, nil
}

func toPayRun(p views.PayRun) *payrollv1.PayRun {
	out := &payrollv1.PayRun{Id: p.ID, Period: p.Period, Status: p.Status, Total: toMoney(p.Total)}
	for _, s := range p.Payslips {
		out.Payslips = append(out.Payslips, &payrollv1.Payslip{
			Id: s.ID, EmployeeId: s.EmployeeID, Gross: toMoney(s.Gross), Tax: toMoney(s.Tax), Net: toMoney(s.Net), TransferId: s.TransferID,
		})
	}
	return out
}

func toMoney(a money.Amount) *payrollv1.Money {
	return &payrollv1.Money{Minor: a.Minor(), Currency: a.Currency()}
}
