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

// An options struct and an executor reusing one context on every call:
// reported.
type options struct {
	Ctx     context.Context // want `struct-field: context.Context stored in a struct: pass ctx as the first parameter of each method that needs it instead`
	Retries int
}

type executor struct {
	ctx  context.Context // want `struct-field: context.Context stored in a struct`
	done func()          // a func field not named for cancelling
}

var _ = []any{worker{}, causeWorker{}, funcCancel{}, queue, serve, options{}, executor{}}
