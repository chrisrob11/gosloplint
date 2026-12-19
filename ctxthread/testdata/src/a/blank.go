package a

import "context"

func lookup(ctx context.Context) (int, error) { return 0, ctx.Err() }

// A blank assigned with = has no type: from artex, gastown and multica,
// where reading it as a cancel func crashed the linter.
func warm() {
	_, _ = lookup(context.Background()) // want `background: `
}
