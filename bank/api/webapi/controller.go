// Package webapi is the demo bank's transfer API.
package webapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
	"github.com/gokoda/ids"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/redis/idem"
)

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

// Controller serves transfers. Store (the Redis client) is injected; the
// ledger is kept in memory, since this is a demo bank.
type Controller struct {
	Store redis.Store

	mu        sync.Mutex
	transfers map[string]Transfer
}

// Register adds the routes.
func (c *Controller) Register(s *httpserver.Server) {
	s.HandleFunc("POST /transfers", c.create)
	s.HandleFunc("GET /transfers/{id}", c.get)
}

// create is idempotent by the Idempotency-Key header. Accounts starting
// with "DOWN-" answer 503, to show callers retrying.
func (c *Controller) create(w http.ResponseWriter, r *http.Request) error {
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
	tr, err := idem.Do(r.Context(), c.Store, "transfer:"+key, 7*24*time.Hour, func(context.Context) (Transfer, error) {
		return c.add(req), nil
	})
	if err != nil {
		return err
	}
	return httpserver.JSON(w, http.StatusCreated, tr)
}

func (c *Controller) get(w http.ResponseWriter, r *http.Request) error {
	c.mu.Lock()
	tr, ok := c.transfers[r.PathValue("id")]
	c.mu.Unlock()
	if !ok {
		return errs.NotFound("transfer %s not found", r.PathValue("id"))
	}
	return httpserver.JSON(w, http.StatusOK, tr)
}

func (c *Controller) add(req transferRequest) Transfer {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transfers == nil {
		c.transfers = map[string]Transfer{}
	}
	tr := Transfer{ID: ids.New("tr"), Account: req.Account, Amount: req.Amount, CreatedAt: time.Now().UTC()}
	c.transfers[tr.ID] = tr
	return tr
}
