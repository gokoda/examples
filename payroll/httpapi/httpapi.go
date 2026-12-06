// Package httpapi is payroll's JSON API. Handlers decode, call the service
// and encode; httpserver turns returned errs errors into status codes.
package httpapi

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

	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/service"
)

// Routes registers the API on srv. Idempotency keys for POST /payruns are
// kept in store for a day.
func Routes(srv *httpserver.Server, svc *service.Service, store redis.Store) {
	h := &handlers{svc: svc, store: store}
	srv.HandleFunc("POST /employees", h.hire)
	srv.HandleFunc("GET /employees", h.listEmployees)
	srv.HandleFunc("GET /employees/{id}", h.getEmployee)
	srv.HandleFunc("POST /payruns", h.createPayRun)
	srv.HandleFunc("GET /payruns/{id}", h.getPayRun)
	srv.HandleFunc("POST /payruns/{id}/approve", h.approve)
}

type handlers struct {
	svc   *service.Service
	store redis.Store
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

func (h *handlers) hire(w http.ResponseWriter, r *http.Request) error {
	var req hireRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	salary, err := money.Parse(req.Salary, req.Currency)
	if err != nil {
		return err
	}
	e, err := h.svc.Hire(r.Context(), service.HireInput{Name: req.Name, Email: req.Email, Salary: salary, BankAccount: req.BankAccount})
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusCreated, e)
}

func (h *handlers) getEmployee(w http.ResponseWriter, r *http.Request) error {
	e, err := h.svc.Employee(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, e)
}

type employeePage struct {
	Items []*domain.Employee `json:"items"`
	Next  string             `json:"next,omitempty"`
}

func (h *handlers) listEmployees(w http.ResponseWriter, r *http.Request) error {
	limit := 50
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			return errs.Invalid("limit must be between 1 and 200")
		}
		limit = n
	}
	page, err := h.svc.Employees(r.Context(), r.URL.Query().Get("after"), limit)
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, employeePage{Items: page.Items, Next: page.Next})
}

type createPayRunRequest struct {
	Period string `json:"period"` // YYYY-MM
}

// createPayRun requires an Idempotency-Key header: a retried request gets
// the first response instead of a "pay run exists" conflict.
func (h *handlers) createPayRun(w http.ResponseWriter, r *http.Request) error {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		return errs.Invalid("the Idempotency-Key header is required").WithCode("idempotency_key_required")
	}
	var req createPayRunRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	p, err := idem.Do(r.Context(), h.store, "idem:payruns:"+key, 24*time.Hour, func(ctx context.Context) (*domain.PayRun, error) {
		return h.svc.CreatePayRun(ctx, req.Period)
	})
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusCreated, p)
}

func (h *handlers) getPayRun(w http.ResponseWriter, r *http.Request) error {
	p, err := h.svc.PayRun(r.Context(), r.PathValue("id"))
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

func (h *handlers) approve(w http.ResponseWriter, r *http.Request) error {
	var req approveRequest
	if err := httpserver.Decode(r, &req); err != nil {
		return err
	}
	p, err := h.svc.Approve(r.Context(), r.PathValue("id"), req.ApprovedBy)
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, p)
}
