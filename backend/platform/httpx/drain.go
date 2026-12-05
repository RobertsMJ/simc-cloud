package httpx

import "context"

// Draining signals that the process has started shutting down, so that long-lived
// handlers (SSE streams) can end and let their clients reconnect to another pod.
// Short requests don't need it. http.Server.Shutdown already waits for them to finish.
type Draining struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func NewDraining() *Draining {
	ctx, cancel := context.WithCancel(context.Background())
	return &Draining{ctx: ctx, cancel: cancel}
}

// Start begins draining. Safe to call more than once and from multiple goroutines.
func (d *Draining) Start() { d.cancel() }

// WithContext returns a copy of parent that is also cancelled when draining starts.
// Always call the returned cancel function.
func (d *Draining) WithContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(d.ctx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}
