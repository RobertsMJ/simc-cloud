package natsx

import (
	"github.com/RobertsMJ/simc-cloud/backend/platform/readiness"
	"github.com/nats-io/nats.go"
	"go.uber.org/fx"
)

var Module = fx.Module(
	"natsx",
	fx.Provide(
		NewNatsConfig,
		NewNatsConnection,
		NewJetstream,
		NewMetrics,
		readiness.AsChecker(NewNatsConnChecker),
	),
	fx.Invoke(registerConnMetrics),
)

type NatsConnChecker struct {
	conn *nats.Conn
}

func NewNatsConnChecker(nc *nats.Conn) *NatsConnChecker {
	return &NatsConnChecker{
		conn: nc,
	}
}

func (c *NatsConnChecker) Check() readiness.CheckResult {
	status := readiness.StatusUnhealthy
	if c.conn != nil && c.conn.IsConnected() {
		status = readiness.StatusHealthy
	}
	return readiness.CheckResult{
		Name:   "nats",
		Status: status,
	}
}
