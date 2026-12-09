// Package registry lets the example services find each other through a
// service registry instead of DNS: DISCOVERY=etcd adds plug/etcd, so the
// servers register themselves and clients can use discovery targets
// (PAYROLL_GRPC_TARGET=discovery:///payroll, BANK_HTTP_BASE_URL=discovery://bank).
// By default nothing is added and services reach each other by DNS name.
package registry

import (
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/plug/etcd"
)

// Settings choose the registry.
type Settings struct {
	Discovery string `env:"DISCOVERY"` // "" (DNS) or etcd
}

// Module adds the registry DISCOVERY names, if any.
func Module() gokoda.Module {
	return gokoda.NewModule("registry", func(b *gokoda.Binder) error {
		var s Settings
		if err := b.Config("", &s); err != nil {
			return err
		}
		switch s.Discovery {
		case "", "dns":
			return nil
		case "etcd":
			return etcd.Module().Setup(b)
		}
		return errs.Invalid("DISCOVERY must be empty, dns or etcd, not %q", s.Discovery)
	})
}
