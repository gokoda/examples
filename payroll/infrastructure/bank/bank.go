// Package bank pays payslips through the bank's HTTP API; it implements
// payrun.Bank on the client httpclient.Module("BANK", bank.New) builds.
package bank

import (
	"context"

	"github.com/gokoda/core/money"
	httpclient "github.com/gokoda/plug/http-client"

	"github.com/gokoda/examples/payroll/domain/payrun"
)

// New returns the bank adapter.
func New(c *httpclient.Client) payrun.Bank { return &client{http: c} }

type client struct{ http *httpclient.Client }

type transferRequest struct {
	Account string       `json:"account"`
	Amount  money.Amount `json:"amount"`
}

type transfer struct {
	ID string `json:"id"`
}

// Transfer sends amount to account. The key goes out as the
// Idempotency-Key header, which also lets httpclient retry the POST safely.
func (c *client) Transfer(ctx context.Context, key, account string, amount money.Amount) (string, error) {
	tr, err := httpclient.Post[transferRequest, transfer](ctx, c.http, "/transfers",
		transferRequest{Account: account, Amount: amount}, httpclient.Header("Idempotency-Key", key))
	return tr.ID, err
}
