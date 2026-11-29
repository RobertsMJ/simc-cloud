package job

import "errors"

var (
	ErrNotFound        = errors.New("job not found")
	ErrConflict        = errors.New("job already exists with a different spec")
	ErrTooManyGearsets = errors.New("too many possible gearsets")
	// ErrInvalidInput means storage rejected a value from the request, so a retry can't succeed.
	ErrInvalidInput = errors.New("invalid job input")
)
