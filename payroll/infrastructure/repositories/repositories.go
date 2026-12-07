// Package repositories implements the domain's repository ports on porm.
// Each embeds the *porm.Repo that porm.Module provides (injected), so it
// only adds the domain's own queries. The repositories take and return
// aggregates; porm stores them through their records (package records),
// whose column names the queries use.
package repositories

import (
	"context"

	"github.com/gokoda/porm"

	"github.com/gokoda/examples/payroll/domain/employee"
	"github.com/gokoda/examples/payroll/domain/payrun"
)

var (
	_ employee.Repository = (*Employees)(nil)
	_ payrun.Repository   = (*PayRuns)(nil)
)

// Employees is the employees table.
type Employees struct{ *porm.Repo[employee.Employee] }

func (r *Employees) All(ctx context.Context) ([]*employee.Employee, error) {
	return r.Order("create_time").All(ctx)
}

func (r *Employees) Page(ctx context.Context, after string, limit int) ([]*employee.Employee, string, error) {
	page, err := r.Order("create_time DESC").Limit(limit).After(after).Page(ctx)
	return page.Items, page.Next, err
}

// PayRuns is the pay_runs table.
type PayRuns struct{ *porm.Repo[payrun.PayRun] }

func (r *PayRuns) ForPeriod(ctx context.Context, period string) (*payrun.PayRun, error) {
	return r.Where("period = ?", period).First(ctx)
}

func (r *PayRuns) Approved(ctx context.Context) ([]*payrun.PayRun, error) {
	return r.Where("status = ?", payrun.StatusApproved).Order("create_time").All(ctx)
}
