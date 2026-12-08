package broker

import (
	"context"
	"strings"
	"testing"

	"github.com/gokoda/core/gokoda"
)

func TestModulePicksTheBroker(t *testing.T) {
	t.Setenv("LOG_FORMAT", "json")
	for broker, want := range map[string]string{"": "pulsar", "pulsar": "pulsar", "nats": "nats"} {
		t.Setenv("BROKER", broker)
		var picked string
		mark := func(name string) gokoda.Module {
			return gokoda.NewModule(name, func(*gokoda.Binder) error { picked = name; return nil })
		}
		if _, err := gokoda.New("svc").Modules(Module(mark("pulsar"), mark("nats"))).Build(context.Background()); err != nil {
			t.Fatal(err)
		}
		if picked != want {
			t.Errorf("BROKER=%q set up %q, want %q", broker, picked, want)
		}
	}
	t.Setenv("BROKER", "kafka")
	none := gokoda.NewModule("x", func(*gokoda.Binder) error { return nil })
	if _, err := gokoda.New("svc").Modules(Module(none, none)).Build(context.Background()); err == nil || !strings.Contains(err.Error(), `not "kafka"`) {
		t.Errorf("unknown broker: %v", err)
	}
}
