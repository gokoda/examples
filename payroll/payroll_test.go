package payroll

import (
	"context"
	"testing"

	"github.com/gokoda/core/config"
)

func TestNewWiresWithoutConnecting(t *testing.T) {
	if _, err := New(context.Background(), Config{}); err != nil {
		t.Fatal(err)
	}
}

func TestConfigNames(t *testing.T) {
	vars := config.Describe("PAYROLL", &Config{})
	for _, name := range []string{"PAYROLL_HTTP_ADDR", "PAYROLL_GRPC_ADDR", "PAYROLL_PG_URL", "PAYROLL_REDIS_ADDRS", "PAYROLL_PULSAR_URL", "PAYROLL_BANK_BASE_URL", "PAYROLL_TAX_PERCENT", "PAYROLL_PAYOUT_EVERY"} {
		if _, ok := vars[name]; !ok {
			t.Errorf("%s is not a setting", name)
		}
	}
}
