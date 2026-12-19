package a

import (
	"bufio"
	"context"
	"net/http"
	"sync"
	"time"
)

// From pinchtab. Not reported: the context is a timer, and the select has a
// case for ctx of its own; made from ctx, both would be ready at once.
func waitPopup(ctx context.Context, captured <-chan string) string {
	waitCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	select {
	case id := <-captured:
		return id
	case <-waitCtx.Done():
		return "fallback"
	case <-ctx.Done():
		return ""
	}
}

// The same select where the context also goes to a call: it keeps ctx's
// values, and still must not end with it.
func waitQuery(ctx context.Context, captured <-chan string) string {
	waitCtx, cancel := context.WithTimeout(context.Background(), time.Second) // want `background-in-scope: context.Background ignores ctx, a context already in scope, beside a select that has a case for each of the two contexts, .*: use context.WithoutCancel\(ctx\)`
	defer cancel()
	if query(waitCtx, "popup") != nil {
		return ""
	}
	select {
	case id := <-captured:
		return id
	case <-waitCtx.Done():
		return "fallback"
	case <-ctx.Done():
		return ""
	}
}

// From magpie: a request the function builds or reads off a connection has
// context.Background for a context, so there is none to use in scope.
func fetchImage(url string) error {
	r, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	_ = r
	return query(context.Background(), url) // want `background: .* add ctx as the first parameter of fetchImage`
}

// It is also started with go, by a server loop.
func bridgeConn(br *bufio.Reader) {
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = query(context.Background(), req.Host) // want `background: .* add ctx as the first parameter of bridgeConn, have each caller pass the one it has, and use context.WithoutCancel\(ctx\) here, .* bridgeConn does not return the error of a cancelled call, so a cancel of ctx itself would pass for a real answer\. A goroutine runs bridgeConn: pass ctx itself only where it is the context of the server that ends that goroutine, never a request's$`
}

func acceptLoop(conns <-chan *bufio.Reader) {
	for c := range conns {
		go bridgeConn(c)
	}
}

// From magpie: a func var, a seam for tests, started with go.
var readNow = func(user string) {
	_ = query(context.Background(), user) // want `background: .* add ctx as the first parameter of readNow, .* A goroutine runs readNow`
}

func mayBeUsedUp(user string) {
	go func() { readNow(user) }()
}

// From radar. Not reported: the answer is kept for the process, so no one
// caller's context may end the work.
var verdict = sync.OnceValue(func() bool { return bucketKey() != "" })

func bucketKey() string { return installKey() }

func installKey() string {
	if query(context.Background(), "installed") != nil {
		return ""
	}
	return "key"
}

var configOnce sync.Once

func config() { configOnce.Do(func() { _ = query(context.Background(), "config") }) }

// Used outside the once too: reported.
func warmUp() error { return query(context.Background(), "warm") } // want `background: .* add ctx as the first parameter of warmUp`

func warmAll() error { configOnce.Do(func() { _ = warmUp() }); return warmUp() }

// From radar: the code ends the package's context and makes another, so no
// Start sets it once.
var (
	liveCtx    context.Context
	liveCancel context.CancelFunc
)

func init() {
	liveCtx, liveCancel = context.WithCancel(context.Background()) // want `background-init: context.Background in init roots a package-level context and its cancel func: .* keep ctx and cancel as its fields, made in its constructor, and make cancelOngoing, which replaces them, a method that ends the old one and sets the new one under the struct's lock`
}

// A caller's context here would end every later operation with that caller.
func cancelOngoing() context.Context {
	liveCancel()
	liveCtx, liveCancel = context.WithCancel(context.Background()) // want `background: context.Background roots a package-level context and its cancel func: .* and make cancelOngoing, which replaces them, a method`
	return liveCtx
}

// From caddy. Not reported: setVar works on the table the context holds and
// on nothing else, so it is the accessor for it.
type varsKey struct{}

func getVar(ctx context.Context, key string) any {
	vars, ok := ctx.Value(varsKey{}).(map[string]any)
	if !ok {
		return nil
	}
	return vars[key]
}

func setVar(ctx context.Context, key string, value any) {
	vars, ok := ctx.Value(varsKey{}).(map[string]any)
	if !ok {
		return
	}
	if value == nil {
		delete(vars, key)
		return
	}
	vars[key] = value
}

// getVar takes a key and returns one entry: no accessor for the table.
func dumpVars(ctx context.Context) error {
	vars, _ := ctx.Value(varsKey{}).(map[string]any) // want `value-outside-accessor: .* add a small func beside the key's declaration`
	for k := range vars {
		if err := query(ctx, k); err != nil {
			return err
		}
		if err := query(ctx, k+"!"); err != nil {
			return err
		}
		if err := query(ctx, k+"?"); err != nil {
			return err
		}
	}
	return nil
}

// From multica: the setter is already there for the middleware to call.
type platformKey struct{}

func withPlatform(ctx context.Context, platform string) context.Context {
	if platform == "" {
		return ctx
	}
	return context.WithValue(ctx, platformKey{}, platform)
}

func platformOf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if v := r.Header.Get("X-Platform"); v != "" {
			ctx = context.WithValue(ctx, platformKey{}, v) // want `withvalue-outside-setter: .*: call withPlatform, the setter this package already has for it\. A value the callee`
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

var _, _, _, _ = waitPopup, waitQuery, fetchImage, acceptLoop
var _, _, _, _ = mayBeUsedUp, verdict, config, warmAll
var _, _, _, _ = cancelOngoing, getVar, setVar, dumpVars
var _, _ = withPlatform, platformOf
