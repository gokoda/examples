package grpcapi

import (
	"context"
	"log/slog"
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	grpcclient "github.com/gokoda/plug/grpc-client"
	grpcserver "github.com/gokoda/plug/grpc-server"
	"github.com/gokoda/plug/redis/memredis"
	"github.com/gokoda/porm/memdb"

	payrollv1 "github.com/gokoda/examples/gen/payroll/v1"
	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/service"
)

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	quiet := slog.New(slog.DiscardHandler)
	db := memdb.New()
	svc := service.New(db, memdb.Repo[domain.Employee](db), memdb.Repo[domain.PayRun](db), memredis.New(), money.Percent(10))
	e, _ := svc.Hire(ctx, service.HireInput{Name: "Ada", Email: "ada@example.com", Salary: money.New(1_000_00, "SLE"), BankAccount: "ACC"})
	p, _ := svc.CreatePayRun(ctx, "2026-12")

	srv := grpcserver.New(grpcserver.Config{Addr: "127.0.0.1:0"}, grpcserver.WithLogger(quiet))
	srv.Register(Register(svc))
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop(ctx)
	conn, err := grpcclient.Dial(ctx, grpcclient.Config{Target: srv.Addr()}, grpcclient.WithLogger(quiet))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Stop(ctx)
	client := payrollv1.NewPayrollServiceClient(conn)

	got, err := client.GetEmployee(ctx, &payrollv1.GetEmployeeRequest{Id: e.ID})
	if err != nil || got.GetEmployee().GetSalary().GetMinor() != 1_000_00 {
		t.Fatalf("GetEmployee = %v, %v", got, err)
	}
	run, err := client.GetPayRun(ctx, &payrollv1.GetPayRunRequest{Id: p.ID})
	if err != nil || run.GetPayRun().GetTotal().GetMinor() != 900_00 || len(run.GetPayRun().GetPayslips()) != 1 {
		t.Fatalf("GetPayRun = %v, %v", run, err)
	}
	_, err = client.GetPayRun(ctx, &payrollv1.GetPayRunRequest{Id: "prun_missing"})
	if err = grpcclient.Error(err); !errs.Is(err, errs.KindNotFound) {
		t.Errorf("missing pay run = %v (%v)", err, errs.KindOf(err))
	}
}
