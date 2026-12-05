package natsx

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"
	"go.uber.org/fx"
)

func NewNatsConnection(lc fx.Lifecycle, cfg *NatsConfig) (*nats.Conn, error) {
	drained := make(chan bool)
	nc, err := nats.Connect(
		cfg.Url,
		nats.MaxReconnects(-1),
		nats.RetryOnFailedConnect(true),
		nats.ClosedHandler(
			func(c *nats.Conn) {
				close(drained)
			},
		),
		nats.ConnectHandler(func(c *nats.Conn) {
			slog.Info("connected to nats")
		}),
		nats.DisconnectErrHandler(func(c *nats.Conn, err error) {
			slog.Error("disconnect error", "err", err)
		}),
		nats.ReconnectHandler(func(c *nats.Conn) {
			slog.Info("attempting reconnect")
		}),
		nats.ReconnectErrHandler(func(c *nats.Conn, err error) {
			slog.Error("failed to reconnect", "err", err)
		}),
		nats.LameDuckModeHandler(func(c *nats.Conn) {
			slog.Warn("lame duck detected")
		}),
	)
	if err != nil {
		slog.Error("failed to connect to NATS", "error", err, "url", cfg.Url)
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			slog.Info("draining nats connection")
			if err := nc.Drain(); err != nil {
				slog.Error("failed to drain nats connection", "err", err)
			}
			select {
			case <-drained:
			case <-ctx.Done():
			}
			return ctx.Err()
		},
	})

	return nc, nil

}
