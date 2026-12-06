// Package services holds payroll's use cases. Their fields are injected:
// ports from infrastructure, other services and settings.
package services

import (
	"context"

	"github.com/gokoda/core/errs"

	"github.com/gokoda/examples/payroll/app/views"
	"github.com/gokoda/examples/payroll/domain/employee"
)

// EmployeeService hires and lists employees.
type EmployeeService struct {
	Employees employee.Repository
}

// Hire adds an employee; a taken email is an errs.KindConflict error.
func (s *EmployeeService) Hire(ctx context.Context, spec employee.Spec) (views.Employee, error) {
	e, err := employee.Hire(spec)
	if err != nil {
		return views.Employee{}, err
	}
	if err := s.Employees.Save(ctx, e); err != nil {
		if errs.Is(err, errs.KindConflict) {
			return views.Employee{}, errs.Conflict("%s is already on the payroll", e.Email()).WithCode("email_taken")
		}
		return views.Employee{}, err
	}
	return views.FromEmployee(e), nil
}

// Get returns one employee.
func (s *EmployeeService) Get(ctx context.Context, id string) (views.Employee, error) {
	e, err := s.Employees.Find(ctx, id)
	if err != nil {
		return views.Employee{}, err
	}
	return views.FromEmployee(e), nil
}

// List returns a page of employees, latest hired first.
func (s *EmployeeService) List(ctx context.Context, after string, limit int) ([]views.Employee, string, error) {
	items, next, err := s.Employees.Page(ctx, after, limit)
	if err != nil {
		return nil, "", err
	}
	out := make([]views.Employee, len(items))
	for i, e := range items {
		out[i] = views.FromEmployee(e)
	}
	return out, next, nil
}
