package natsx

import (
	"github.com/RobertsMJ/simc-cloud/backend/transport/queue"
	"go.uber.org/fx"
)

func NewSubscriberModule[T any](id string) fx.Option {
	return fx.Module(
		"natsx_subscriber_"+id,
		fx.Provide(fx.Private, func() (*SubscriberConfig, error) {
			return NewSubscriberConfig(id)
		}),
		fx.Provide(
			fx.Annotate(NewSubscriber[T], fx.As(new(queue.Subscriber[T]))),
		),
	)
}
