package search

import (
	"context"
	"testing"
)

func TestServiceWiresWithoutInfrastructure(t *testing.T) {
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("PAYROLL_GRPC_TARGET", "payroll:9090")
	if _, err := Service().Build(context.Background()); err != nil {
		t.Fatal(err)
	}
}
