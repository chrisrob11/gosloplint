// Package go123 is a module on Go 1.23, where testing.T has no Context.
package go123

import (
	"context"
	"testing"
	"time"
)

func query(ctx context.Context) error { return ctx.Err() }

// From larkcli: the helper already bounds its work, and t.Context() would
// not compile. Not reported.
func RunCmd(t *testing.T) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return query(ctx)
}

func StartServer(t *testing.T) error {
	return query(context.Background()) // want `background-test: context.Background in a test helper, which nothing cancels when the test ends: use ctx, cancel := context.WithCancel\(context.Background\(\)\) and t.Cleanup\(cancel\) \(t.Context\(\) needs Go 1.24\)`
}

func save(ctx context.Context) error {
	defer query(context.Background()) // want `background-in-scope: .* use context.WithoutCancel\(ctx\)`
	return query(ctx)
}

var _ = save
