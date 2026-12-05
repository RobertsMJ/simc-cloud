package queue

import "context"

// Subscribe delivers events published for key until ctx ends or the
// subscription can no longer guarantee it has seen every event, then closes the channel.
type Subscriber[T any] interface {
	Subscribe(ctx context.Context, key string) (<-chan T, error)
}
