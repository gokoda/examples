package bank

import (
	"context"
	"testing"
)

func TestNewWiresWithoutConnecting(t *testing.T) {
	if _, err := New(context.Background(), Config{}); err != nil {
		t.Fatal(err)
	}
}
