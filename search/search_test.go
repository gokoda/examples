package search

import (
	"context"
	"strings"
	"testing"

	"github.com/gokoda/core/config"
	grpcclient "github.com/gokoda/plug/grpc-client"
)

func TestNewWiresWithoutConnecting(t *testing.T) {
	a, err := New(context.Background(), Config{Payroll: grpcclient.Config{Target: "localhost:1"}})
	if err != nil || a == nil {
		t.Fatalf("New = %v", err)
	}
}

func TestConfigNames(t *testing.T) {
	vars := config.Describe("SEARCH", &Config{})
	for _, name := range []string{"SEARCH_HTTP_ADDR", "SEARCH_ES_ADDRESSES", "SEARCH_PULSAR_URL", "SEARCH_PAYROLL_TARGET", "SEARCH_OTEL_ENDPOINT", "SEARCH_LOG_LEVEL"} {
		if _, ok := vars[name]; !ok {
			t.Errorf("%s missing from %v", name, strings.Join(keys(vars), " "))
		}
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
