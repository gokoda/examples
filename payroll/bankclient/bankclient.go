// Package bankclient pays payslips through the bank's HTTP API. It
// implements service.Bank.
package bankclient

import (
	"context"

	"github.com/gokoda/core/money"
	httpclient "github.com/gokoda/plug/http-client"
)

// Client calls the bank.
type Client struct{ http *httpclient.Client }

// New returns a bank client; cfg.BaseURL points at the bank.
func New(cfg httpclient.Config, opts ...httpclient.Option) *Client {
	return &Client{http: httpclient.New(cfg, append([]httpclient.Option{httpclient.WithName("bank"), httpclient.WithCaller("payroll")}, opts...)...)}
}

type transferRequest struct {
	Account string       `json:"account"`
	Amount  money.Amount `json:"amount"`
}

type transfer struct {
	ID string `json:"id"`
}

// Transfer sends amount to account. The key goes out as the Idempotency-Key
// header, which also makes the POST safe for httpclient to retry.
func (c *Client) Transfer(ctx context.Context, key, account string, amount money.Amount) (string, error) {
	tr, err := httpclient.Post[transferRequest, transfer](ctx, c.http, "/transfers",
		transferRequest{Account: account, Amount: amount}, httpclient.Header("Idempotency-Key", key))
	return tr.ID, err
}
