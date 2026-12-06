package bankclient

import (
	"context"
	"log/slog"
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	httpclient "github.com/gokoda/plug/http-client"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis/memredis"

	"github.com/gokoda/examples/bank"
)

func TestTransferAgainstTheBank(t *testing.T) {
	quiet := slog.New(slog.DiscardHandler)
	srv := httpserver.New(httpserver.Config{}, httpserver.WithLogger(quiet))
	bank.Routes(srv, memredis.New())
	c := New(httpclient.Config{BaseURL: "http://bank", Retries: -1},
		httpclient.WithTransport(httpclient.HandlerTransport(srv.Handler())), httpclient.WithLogger(quiet))
	ctx := context.Background()

	first, err := c.Transfer(ctx, "slip_1", "ACC-1", money.New(850_00, "SLE"))
	if err != nil || first == "" {
		t.Fatal(first, err)
	}
	again, err := c.Transfer(ctx, "slip_1", "ACC-1", money.New(850_00, "SLE"))
	if err != nil || again != first {
		t.Errorf("same key must return the same transfer: %s vs %s, %v", again, first, err)
	}
	if _, err := c.Transfer(ctx, "slip_2", "DOWN-1", money.New(1, "SLE")); !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("bank outage = %v", err)
	}
	if _, err := c.Transfer(ctx, "slip_3", "ACC-1", money.New(0, "SLE")); !errs.Is(err, errs.KindInvalid) {
		t.Errorf("zero amount = %v", err)
	}
}
