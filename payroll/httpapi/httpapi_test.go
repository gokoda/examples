package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gokoda/core/money"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis/memredis"
	"github.com/gokoda/porm/memdb"

	"github.com/gokoda/examples/payroll/domain"
	"github.com/gokoda/examples/payroll/service"
)

func newAPI(t *testing.T) http.Handler {
	t.Helper()
	db, store := memdb.New(), memredis.New()
	svc := service.New(db, memdb.Repo[domain.Employee](db), memdb.Repo[domain.PayRun](db), store, money.Percent(15))
	srv := httpserver.New(httpserver.Config{}, httpserver.WithLogger(slog.New(slog.DiscardHandler)))
	Routes(srv, svc, store)
	return srv.Handler()
}

func call(t *testing.T, h http.Handler, method, path, body string, headers ...string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestAPI(t *testing.T) {
	h := newAPI(t)
	code, emp := call(t, h, "POST", "/employees", `{"name":"Ada","email":"ada@example.com","salary":"2,500.00","currency":"SLE","bank_account":"ACC-1"}`)
	if code != 201 || emp["salary_minor"] != float64(250000) {
		t.Fatalf("hire = %d %v", code, emp)
	}
	if code, body := call(t, h, "POST", "/employees", `{"name":"Ada","email":"ada@example.com","salary":"1","currency":"SLE","bank_account":"A"}`); code != 409 {
		t.Errorf("duplicate = %d %v", code, body)
	}
	if code, body := call(t, h, "POST", "/employees", `{"name":"","email":"x","salary":"1","currency":"SLE"}`); code != 400 {
		t.Errorf("invalid = %d %v", code, body)
	}
	if code, _ := call(t, h, "GET", "/employees/"+emp["id"].(string), ""); code != 200 {
		t.Errorf("get employee = %d", code)
	}
	if code, list := call(t, h, "GET", "/employees?limit=10", ""); code != 200 || len(list["items"].([]any)) != 1 {
		t.Errorf("list = %d %v", code, list)
	}
	if code, _ := call(t, h, "GET", "/employees?limit=0", ""); code != 400 {
		t.Errorf("bad limit = %d", code)
	}

	if code, _ := call(t, h, "POST", "/payruns", `{"period":"2026-12"}`); code != 400 {
		t.Errorf("missing idempotency key = %d", code)
	}
	code, run := call(t, h, "POST", "/payruns", `{"period":"2026-12"}`, "Idempotency-Key", "k1")
	if code != 201 || run["status"] != "draft" {
		t.Fatalf("create pay run = %d %v", code, run)
	}
	code, again := call(t, h, "POST", "/payruns", `{"period":"2026-12"}`, "Idempotency-Key", "k1")
	if code != 201 || again["id"] != run["id"] {
		t.Errorf("retry with the same key = %d %v", code, again)
	}
	if code, _ := call(t, h, "POST", "/payruns", `{"period":"2026-12"}`, "Idempotency-Key", "k2"); code != 409 {
		t.Errorf("new key, same period = %d", code)
	}
	id := run["id"].(string)
	if code, _ := call(t, h, "POST", "/payruns/"+id+"/approve", `{}`); code != 400 {
		t.Errorf("approve without approver = %d", code)
	}
	if code, body := call(t, h, "POST", "/payruns/"+id+"/approve", `{"approved_by":"cfo"}`); code != 200 || body["status"] != "approved" {
		t.Errorf("approve = %d %v", code, body)
	}
	if code, body := call(t, h, "POST", "/payruns/"+id+"/approve", `{"approved_by":"cfo"}`); code != 422 || body["error"].(map[string]any)["code"] != "not_draft" {
		t.Errorf("approve twice = %d %v", code, body)
	}
	if code, body := call(t, h, "GET", "/payruns/"+id, ""); code != 200 || body["status"] != "approved" {
		t.Errorf("get pay run = %d %v", code, body)
	}
	if code, _ := call(t, h, "GET", "/payruns/prun_nope", ""); code != 404 {
		t.Errorf("missing pay run = %d", code)
	}
}
