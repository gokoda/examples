package bank

import (
	"context"
	"log/slog"
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	httpclient "github.com/gokoda/plug/http-client"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis/memredis"

	"github.com/gokoda/examples/bank/api/webapi"
)

// TestAgainstTheBank runs the adapter against the demo bank's handler.
func TestAgainstTheBank(t *testing.T) {
	quiet := slog.New(slog.DiscardHandler)
	srv := httpserver.New(httpserver.Config{}, httpserver.WithLogger(quiet))
	(&webapi.Controller{Store: memredis.New()}).Register(srv)
	b := New(httpclient.New(httpclient.Config{BaseURL: "http://bank", Retries: -1},
		httpclient.WithTransport(httpclient.HandlerTransport(srv.Handler())), httpclient.WithLogger(quiet)))
	ctx := context.Background()

	first, err := b.Transfer(ctx, "slip_1", "ACC-1", money.New(850_00, "SLE"))
	if err != nil || first == "" {
		t.Fatal(first, err)
	}
	if again, err := b.Transfer(ctx, "slip_1", "ACC-1", money.New(850_00, "SLE")); err != nil || again != first {
		t.Errorf("same key must return the same transfer: %s vs %s, %v", again, first, err)
	}
	if _, err := b.Transfer(ctx, "slip_2", "DOWN-1", money.New(1, "SLE")); !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("bank outage = %v", err)
	}
	if _, err := b.Transfer(ctx, "slip_3", "ACC-1", money.New(0, "SLE")); !errs.Is(err, errs.KindInvalid) {
		t.Errorf("zero amount = %v", err)
	}
}
