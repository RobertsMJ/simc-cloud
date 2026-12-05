package natsx

import (
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
)

func NewJetstream(nc *nats.Conn) (jetstream.JetStream, error) {
	slog.Debug("initializing jetstream connection")

	js, err := jetstream.New(nc)
	if err != nil {
		slog.Error("failed to create JetStream context", "error", err)
		return nil, fmt.Errorf("failed to create JetStream context: %w", err)
	}

	return js, nil
}

func registerConnMetrics(reg prometheus.Registerer, js jetstream.JetStream) {
	conn := js.Conn()
	reg.MustRegister(
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Namespace: "natsx", Name: "connected"}, func() float64 {
			if conn.IsConnected() {
				return 1
			}
			return 0
		}),
		prometheus.NewCounterFunc(prometheus.CounterOpts{Namespace: "natsx", Name: "reconnects_total"}, func() float64 {
			return float64(conn.Stats().Reconnects)
		}),
	)
}
