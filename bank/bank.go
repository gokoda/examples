// Package bank is a stand-in for a real bank's transfer API, so payroll
// has something to pay through: an HTTP server and Redis for idempotency.
package bank

import (
	"github.com/gokoda/core/gokoda"
	httpserver "github.com/gokoda/plug/http-server"
	"github.com/gokoda/plug/redis"
	"github.com/gokoda/plug/telemetry"

	"github.com/gokoda/examples/bank/api/webapi"
	"github.com/gokoda/examples/internal/registry"
)

// Service assembles the bank service.
func Service() *gokoda.Service {
	return gokoda.New("bank").Modules(
		telemetry.Module(),
		redis.Module(),
		registry.Module(),
		httpserver.Module(httpserver.WithControllers(&webapi.Controller{})),
	)
}
