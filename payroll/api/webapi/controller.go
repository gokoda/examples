// Package webapi is payroll's JSON API for people (HTTP_SERVER_ADDR).
// Handlers decode, call a use case and encode; httpserver turns returned
// errs errors into status codes.
package webapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/redis/idem"

	"github.com/gokoda/examples/payroll/app/services"
	"github.com/gokoda/examples/payroll/app/views"
	"github.com/gokoda/examples/payroll/domain/employee"
)

// Controller serves employees and pay runs. Its fields are injected.
type Controller struct {
	Employees *services.EmployeeService
	PayRuns   *services.PayRunService
	Store     redis.Store // idempotency keys
}

// Register adds the routes.
func (c *Controller) Register(s *httpserver.Server) {
	s.HandleFunc("POST /employees", c.hire)
	s.HandleFunc("GET /employees", c.listEmployees)
	s.HandleFunc("GET /employees/{id}", c.getEmployee)
	s.HandleFunc("POST /payruns", c.createPayRun)
	s.HandleFunc("GET /payruns/{id}", c.getPayRun)
	s.HandleFunc("POST /payruns/{id}/approve", c.approve)
}

type hireRequest struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Salary      string `json:"salary"`   // decimal, such as "2500.00"
	Currency    string `json:"currency"` // ISO 4217
	BankAccount string `json:"bank_account"`
}

func (r hireRequest) Validate() error {
	var v ddd.Violations
	v.Check(len(r.Currency) == 3, "currency", "must be an ISO 4217 code")
	v.Check(r.Salary != "", "salary", "is required")
	return v.Err()
}

func (c *Controller) hire(w http.ResponseWriter, r *http.Request) error {
	var req hireRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	salary, err := money.Parse(req.Salary, req.Currency)
	if err != nil {
		return err
	}
	e, err := c.Employees.Hire(r.Context(), employee.Spec{Name: req.Name, Email: req.Email, Salary: salary, BankAccount: req.BankAccount})
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusCreated, e)
}

func (c *Controller) getEmployee(w http.ResponseWriter, r *http.Request) error {
	e, err := c.Employees.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, e)
}

type employeePage struct {
	Items []views.Employee `json:"items"`
	Next  string           `json:"next,omitempty"`
}

func (c *Controller) listEmployees(w http.ResponseWriter, r *http.Request) error {
	limit := 50
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			return errs.Invalid("limit must be between 1 and 200")
		}
		limit = n
	}
	items, next, err := c.Employees.List(r.Context(), r.URL.Query().Get("after"), limit)
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, employeePage{Items: items, Next: next})
}

type createPayRunRequest struct {
	Period string `json:"period"` // YYYY-MM
}

// createPayRun needs an Idempotency-Key header: a retried request gets the
// first response instead of a "pay run exists" conflict.
func (c *Controller) createPayRun(w http.ResponseWriter, r *http.Request) error {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		return errs.Invalid("the Idempotency-Key header is required").WithCode("idempotency_key_required")
	}
	var req createPayRunRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	p, err := idem.Do(r.Context(), c.Store, "idem:payruns:"+key, 24*time.Hour, func(ctx context.Context) (views.PayRun, error) {
		return c.PayRuns.Create(ctx, req.Period)
	})
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusCreated, p)
}

func (c *Controller) getPayRun(w http.ResponseWriter, r *http.Request) error {
	p, err := c.PayRuns.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, p)
}

type approveRequest struct {
	ApprovedBy string `json:"approved_by"`
}

func (r approveRequest) Validate() error {
	var v ddd.Violations
	v.Check(r.ApprovedBy != "", "approved_by", "is required")
	return v.Err()
}

func (c *Controller) approve(w http.ResponseWriter, r *http.Request) error {
	var req approveRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	p, err := c.PayRuns.Approve(r.Context(), r.PathValue("id"), req.ApprovedBy)
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, p)
}
