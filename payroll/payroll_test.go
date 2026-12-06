package payroll

import (
	"context"
	"testing"
)

func TestServiceWiresWithoutInfrastructure(t *testing.T) {
	t.Setenv("LOG_LEVEL", "warn")
	if _, err := Service().Build(context.Background()); err != nil {
		t.Fatal(err)
	}
}
