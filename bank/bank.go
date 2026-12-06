// Package bank is a stand-in for a real bank's transfer API, so the payroll
// service has something to pay through. Transfers are idempotent by the
// Idempotency-Key header, kept in Redis; accounts starting with "DOWN-"
// answer 503, to show payroll retrying.
package bank

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/config"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/log"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/redis/idem"
	"github.com/gokoda/plug/telemetry"
)

// Config is the bank's settings, loaded from BANK_* variables.
type Config struct {
	HTTP      httpserver.Config `env:"HTTP"`
	Redis     redis.Config      `env:"REDIS"`
	Telemetry telemetry.Config  `env:"OTEL"`
	Log       log.Config
}

// New builds the bank service.
func New(ctx context.Context, cfg Config) (*app.App, error) {
	tel, err := telemetry.Setup(ctx, "bank", cfg.Telemetry)
	if err != nil {
		return nil, err
	}
	a := app.New("bank", app.WithLogger(slog.New(telemetry.LogHandler(log.New(cfg.Log).Handler()))))
	rdb, err := redis.Open(ctx, cfg.Redis, redis.WithLogger(a.Logger()))
	if err != nil {
		return nil, err
	}
	srv := httpserver.New(cfg.HTTP, httpserver.WithHealth(a.Health()), httpserver.WithLogger(a.Logger()))
	Routes(srv, rdb)
	a.Add(tel, rdb, srv)
	return a, nil
}

// Main loads the configuration and runs the service until it is stopped.
func Main() error {
	var cfg Config
	if err := config.Load("BANK", &cfg); err != nil {
		return err
	}
	a, err := New(context.Background(), cfg)
	if err != nil {
		return err
	}
	return a.Run(context.Background())
}

// Transfer is money sent to an account.
type Transfer struct {
	ID        string       `json:"id"`
	Account   string       `json:"account"`
	Amount    money.Amount `json:"amount"`
	CreatedAt time.Time    `json:"created_at"`
}

type transferRequest struct {
	Account string       `json:"account"`
	Amount  money.Amount `json:"amount"`
}

func (r transferRequest) Validate() error {
	if r.Account == "" || r.Amount.IsZero() || r.Amount.IsNegative() {
		return errs.Invalid("a transfer needs an account and a positive amount")
	}
	return nil
}

// Routes registers the bank's API on srv.
func Routes(srv *httpserver.Server, store redis.Store) {
	l := &ledger{transfers: map[string]Transfer{}}
	srv.HandleFunc("POST /transfers", func(w http.ResponseWriter, r *http.Request) error {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			return errs.Invalid("the Idempotency-Key header is required")
		}
		var req transferRequest
		if err := httpserver.Decode(r, &req); err != nil {
			return err
		}
		if strings.HasPrefix(req.Account, "DOWN-") {
			return errs.Unavailable("the bank cannot reach %s right now", req.Account)
		}
		tr, err := idem.Do(r.Context(), store, "bank:transfer:"+key, 7*24*time.Hour, func(context.Context) (Transfer, error) {
			return l.add(req), nil
		})
		if err != nil {
			return err
		}
		return httpserver.JSON(w, http.StatusCreated, tr)
	})
	srv.HandleFunc("GET /transfers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		tr, ok := l.get(r.PathValue("id"))
		if !ok {
			return errs.NotFound("transfer %s not found", r.PathValue("id"))
		}
		return httpserver.JSON(w, http.StatusOK, tr)
	})
}

// ledger keeps transfers in memory: this is a demo bank.
type ledger struct {
	mu        sync.Mutex
	transfers map[string]Transfer
}

func (l *ledger) add(req transferRequest) Transfer {
	l.mu.Lock()
	defer l.mu.Unlock()
	tr := Transfer{ID: ids.New("tr"), Account: req.Account, Amount: req.Amount, CreatedAt: time.Now().UTC()}
	l.transfers[tr.ID] = tr
	return tr
}

func (l *ledger) get(id string) (Transfer, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	tr, ok := l.transfers[id]
	return tr, ok
}
