// Package esindex implements app.Index on Elasticsearch.
package esindex

import (
	"context"

	"github.com/gokoda/plug/es"

	"github.com/gokoda/examples/search/app"
)

var _ app.Index = (*Payslips)(nil)

// Mappings is the payslips index definition.
var Mappings = map[string]any{"mappings": map[string]any{"properties": map[string]any{
	"id":            map[string]any{"type": "keyword"},
	"pay_run_id":    map[string]any{"type": "keyword"},
	"period":        map[string]any{"type": "keyword"},
	"status":        map[string]any{"type": "keyword"},
	"employee_id":   map[string]any{"type": "keyword"},
	"employee_name": map[string]any{"type": "text"},
	"email":         map[string]any{"type": "keyword"},
	"currency":      map[string]any{"type": "keyword"},
	"gross":         map[string]any{"type": "long"},
	"tax":           map[string]any{"type": "long"},
	"net":           map[string]any{"type": "long"},
	"transfer_id":   map[string]any{"type": "keyword"},
}}}

// Payslips is the "payslips" index. ES is injected; as an app.Component it
// creates the index when the service starts, after the client.
type Payslips struct {
	ES *es.Client
}

func (p *Payslips) index() *es.Index[app.Payslip] { return es.NewIndex[app.Payslip](p.ES, "payslips") }

func (p *Payslips) Name() string                    { return "payslips-index" }
func (p *Payslips) Start(ctx context.Context) error { return p.index().Ensure(ctx, Mappings) }
func (p *Payslips) Stop(context.Context) error      { return nil }

func (p *Payslips) Put(ctx context.Context, doc app.Payslip) error {
	return p.index().Put(ctx, doc.ID, doc)
}

func (p *Payslips) Search(ctx context.Context, q app.Query) (app.Page, error) {
	query := es.Bool()
	for field, v := range map[string]string{"employee_id": q.EmployeeID, "period": q.Period, "status": q.Status} {
		if v != "" {
			query = query.Filter(es.Term(field, v))
		}
	}
	if q.Text != "" {
		query = query.Must(es.Match("employee_name", q.Text))
	}
	res, err := p.index().Search(ctx, es.Search{Query: query, Sort: es.By(es.Desc("period"), es.Asc("id")), Size: q.Limit, After: q.After})
	if err != nil {
		return app.Page{}, err
	}
	out := app.Page{Total: res.Total, Next: res.Next, Items: make([]app.Payslip, 0, len(res.Hits))}
	for _, h := range res.Hits {
		out.Items = append(out.Items, h.Source)
	}
	return out, nil
}
