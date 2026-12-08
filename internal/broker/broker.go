// Package broker lets the example services run on Pulsar or NATS: the
// BROKER setting picks one, and nothing else in a service changes.
package broker

import (
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/gokoda"
)

// Settings choose the broker.
type Settings struct {
	Broker string `env:"BROKER" default:"pulsar"` // pulsar or nats
}

// Module sets up onPulsar or onNATS, as BROKER says.
func Module(onPulsar, onNATS gokoda.Module) gokoda.Module {
	return gokoda.NewModule("broker", func(b *gokoda.Binder) error {
		var s Settings
		if err := b.Config("", &s); err != nil {
			return err
		}
		switch s.Broker {
		case "pulsar":
			return onPulsar.Setup(b)
		case "nats":
			return onNATS.Setup(b)
		}
		return errs.Invalid("BROKER must be pulsar or nats, not %q", s.Broker)
	})
}
