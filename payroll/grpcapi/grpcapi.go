// Package grpcapi serves payroll over gRPC for other services. Errors
// returned from the service are errs errors; grpcserver turns their kinds
// into status codes, and grpcclient turns them back on the other side.
package grpcapi

import (
	"context"

	"google.golang.org/grpc"

	"github.com/gokoda/core/money"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/service"
)

// Register adds the PayrollService to s; pass it to grpcserver's Register.
func Register(svc *service.Service) func(s *grpc.Server) {
	return func(s *grpc.Server) { payrollv1.RegisterPayrollServiceServer(s, &server{svc: svc}) }
}

type server struct {
	payrollv1.UnimplementedPayrollServiceServer
	svc *service.Service
}

func (s *server) GetEmployee(ctx context.Context, req *payrollv1.GetEmployeeRequest) (*payrollv1.GetEmployeeResponse, error) {
	e, err := s.svc.Employee(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &payrollv1.GetEmployeeResponse{Employee: &payrollv1.Employee{
		Id: e.ID, Name: e.Name, Email: e.Email, Salary: toMoney(e.Salary()), BankAccount: e.BankAccount,
	}}, nil
}

func (s *server) GetPayRun(ctx context.Context, req *payrollv1.GetPayRunRequest) (*payrollv1.GetPayRunResponse, error) {
	p, err := s.svc.PayRun(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &payrollv1.GetPayRunResponse{PayRun: toPayRun(p)}, nil
}

func toPayRun(p *domain.PayRun) *payrollv1.PayRun {
	out := &payrollv1.PayRun{Id: p.ID, Period: p.Period, Status: p.Status, Total: toMoney(p.Total())}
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
