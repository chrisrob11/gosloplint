// Package go120 is a module on Go 1.20, which has no context.WithoutCancel.
package go120

import "context"

func query(ctx context.Context) error { return ctx.Err() }

// Not reported: work that must outlive ctx has nothing better here.
func save(ctx context.Context) error {
	defer query(context.Background())
	return query(ctx)
}

func detach() {
	go query(context.Background())
	go func() { _ = query(context.Background()) }()
}

func each(ctx context.Context, run func(func(context.Context))) {
	run(func(ctx context.Context) { _ = query(context.Background()) })
}

func load(ctx context.Context) {
	if query(context.Background()) == nil { // want `background-in-scope: .* pass ctx if this work should stop when the caller gives up; if it must finish, or you cannot tell, keep context.Background and say why in a comment \(context.WithoutCancel needs Go 1.21\)`
		return
	}
}

func plain() error {
	return query(context.Background()) // want `background: .* have each caller pass the one it has\. Nothing in this package calls plain: if nothing else in the module does, delete it instead$`
}

var _, _, _, _, _ = save, detach, each, load, plain
