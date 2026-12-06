// Package webapi serves payslip searches over HTTP.
package webapi

import (
	"net/http"
	"strconv"

	"github.com/gokoda/core/errs"
	httpserver "github.com/gokoda/plug/http-server"

	"github.com/gokoda/examples/search/app"
)

// Controller serves GET /payslips; Index is injected.
type Controller struct {
	Index app.Index
}

// Register adds the routes.
func (c *Controller) Register(s *httpserver.Server) {
	s.HandleFunc("GET /payslips", c.search)
}

// search takes q (employee name), employee, period and status filters,
// limit, and after (the previous page's next cursor).
func (c *Controller) search(w http.ResponseWriter, r *http.Request) error {
	v := r.URL.Query()
	q := app.Query{Text: v.Get("q"), EmployeeID: v.Get("employee"), Period: v.Get("period"), Status: v.Get("status"), After: v.Get("after"), Limit: 20}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			return errs.Invalid("limit must be between 1 and 100")
		}
		q.Limit = n
	}
	page, err := c.Index.Search(r.Context(), q)
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusOK, page)
}
