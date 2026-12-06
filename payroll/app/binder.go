// Package app is payroll's use-case layer: services that load aggregates,
// call their methods and save them, and the views the APIs return.
package app

import (
	"time"

	"github.com/gokoda/core/gokoda"
	"github.com/gokoda/core/money"
)

// Settings are payroll's own settings, read from PAYROLL_*.
type Settings struct {
	TaxPercent  int64         `env:"TAX_PERCENT" default:"15"`   // flat tax withheld from gross pay
	PayoutEvery time.Duration `env:"PAYOUT_EVERY" default:"30s"` // how often approved runs are paid
}

// TaxRate returns the tax rate.
func (s *Settings) TaxRate() money.BasisPoints { return money.Percent(s.TaxPercent) }

// Bind registers the app layer's values. The services are built
// automatically where they are injected.
func Bind(b *gokoda.Binder) {
	var s Settings
	b.Fail(b.Config("PAYROLL", &s))
	gokoda.Supply(b, &s)
}
