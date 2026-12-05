package queue

import "context"

type Publisher[T any] interface {
	Publish(ctx context.Context, msg T) error
}

// Identifiable messages are deduplicated by MessageID, which must be unique
// across the stream. Duplicates are only dropped within the stream's duplicate window.
type Identifiable interface {
	MessageID() string
}

// SubjectSuffixed provides a suffix for the subject used in publishing.
type SubjectSuffixed interface {
	SubjectSuffix() string
}
