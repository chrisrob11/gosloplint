package a

import "context"

// A struct holding the cancel func owns the context's lifetime: not
// reported.
type worker struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type causeWorker struct {
	ctx  context.Context
	stop context.CancelCauseFunc
}

type funcCancel struct {
	ctx      context.Context
	cancelFn func()
}

// A work item sent on a channel carries its context, as http.Request does:
// not reported.
type job struct {
	ctx context.Context
	id  int
}

var queue = make(chan job)

type request struct {
	ctx   context.Context
	reply chan error
}

func serve(reqs <-chan *request) {
	for r := range reqs {
		r.reply <- r.ctx.Err()
	}
}

// Not reported: an options struct and an executor built with the caller's
// context hold that caller's context, not one made from nothing.
type options struct {
	Ctx     context.Context
	Retries int
}

type executor struct {
	ctx  context.Context
	done func() // a func field not named for cancelling
}

// Not reported: one run of a gate decision, built per call with the
// caller's context, as http.Request carries its own.
type TargetCheck struct {
	ctx  context.Context
	tool string
}

func gate(ctx context.Context, tool string) error {
	c := &TargetCheck{ctx: ctx, tool: tool}
	return c.ctx.Err()
}

// Not reported: a queued work item carries its submitter's context in a
// mutex-guarded slice, not a channel, so the worker can honour its
// cancellation.
type SupplementInput struct {
	ctx  context.Context
	text string
}

type supplements struct{ pending []*SupplementInput }

func (s *supplements) add(ctx context.Context, text string) {
	s.pending = append(s.pending, &SupplementInput{ctx: ctx, text: text})
}

// Not reported: a component's own lifetime, set by Start from the context
// main passes, bounds its background queues.
type Tracker struct {
	ctx   context.Context
	queue []string
}

// Start runs the tracker until ctx ends.
func (t *Tracker) Start(ctx context.Context) { t.ctx = ctx }

var _ = []any{worker{}, causeWorker{}, funcCancel{}, queue, serve, options{}, executor{}, gate, (*supplements).add}
