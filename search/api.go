package search

import (
	"net/http"
	"strconv"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/plug/es"
	httpserver "github.com/gokoda/plug/http-server"
)

// Routes registers the search API: GET /payslips with optional q (employee
// name), employee, period and status filters, limit and after (the
// previous page's next cursor).
func Routes(srv *httpserver.Server, client *es.Client) {
	payslips := es.NewIndex[Payslip](client, "payslips")
	srv.HandleFunc("GET /payslips", func(w http.ResponseWriter, r *http.Request) error {
		q := r.URL.Query()
		limit := 20
		if s := q.Get("limit"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 100 {
				return errs.Invalid("limit must be between 1 and 100")
			}
			limit = n
		}
		query := es.Bool()
		for field, param := range map[string]string{"employee_id": "employee", "period": "period", "status": "status"} {
			if v := q.Get(param); v != "" {
				query = query.Filter(es.Term(field, v))
			}
		}
		if text := q.Get("q"); text != "" {
			query = query.Must(es.Match("employee_name", text))
		}
		res, err := payslips.Search(r.Context(), es.Search{
			Query: query,
			Sort:  es.By(es.Desc("period"), es.Asc("id")),
			Size:  limit,
			After: q.Get("after"),
		})
		if err != nil {
			return err
		}
		out := page{Total: res.Total, Items: make([]Payslip, 0, len(res.Hits)), Next: res.Next}
		for _, h := range res.Hits {
			out.Items = append(out.Items, h.Source)
		}
		return httpserver.JSON(w, http.StatusOK, out)
	})
}

type page struct {
	Total int64     `json:"total"`
	Items []Payslip `json:"items"`
	Next  string    `json:"next,omitempty"`
}
