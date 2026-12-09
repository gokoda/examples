package registry_test

import (
	"context"
	"testing"

	"github.com/gokoda/core/discovery"
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/examples/internal/registry"
)

type finder struct {
	Registry discovery.Registry `inject:",optional"`
}

func TestModule(t *testing.T) {
	for _, tc := range []struct {
		value   string
		wantReg bool
		wantErr bool
	}{{"", false, false}, {"dns", false, false}, {"etcd", true, false}, {"consul", false, true}} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("DISCOVERY", tc.value)
			f := &finder{}
			_, err := gokoda.New("payroll").Modules(registry.Module()).
				Bind(func(b *gokoda.Binder) { b.Use(f) }).
				Build(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if (f.Registry != nil) != tc.wantReg {
				t.Fatalf("registry = %v, want one: %v", f.Registry, tc.wantReg)
			}
		})
	}
}
