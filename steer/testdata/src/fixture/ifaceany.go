package fixture

import "io/fs"

// Page is read by templates: Param takes and returns any, as a template
// passes and receives it, and Options is a map of keys the user writes.
type Page interface {
	Param(key any) (any, error)
	Options() map[string]any
	Merge(other any) (any, error)
}

// Runner has an implementation per provider, each with its own response
// type behind any: a type parameter names it.
type Runner interface {
	Send(prompt string) (any, error) // want `returns-any: Runner.Send returns any, and 2 types implement Runner here: make the interface generic over the result \(Runner\[R any\], with R in place of any\)`
	// Append's implementations return what they were given: no type to
	// name.
	Append(conv []any, resp any) []any
}

type claudeResponse struct{ text string }

type openAIResponse struct{ choices []string }

type claudeRunner struct{}

func (claudeRunner) Send(prompt string) (any, error) { return claudeResponse{text: prompt}, nil }

func (claudeRunner) Append(conv []any, resp any) []any { return append(conv, resp) }

type openAIRunner struct{}

func (openAIRunner) Send(prompt string) (any, error) {
	return openAIResponse{choices: []string{prompt}}, nil
}

func (openAIRunner) Append(conv []any, resp any) []any { return append(conv, resp) }

// FileInfo mirrors fs.FileInfo, whose Sys returns any: not reported.
type FileInfo interface {
	fs.FileInfo
	Meta() int
}

// Optionals restates fs.FileInfo's Sys: not reported.
type Optionals interface {
	Sys() any
}

// Merger takes and returns any for templates, and has two
// implementations: the door is left alone.
type Merger interface {
	MergeAny(other any) (any, error)
}

type pages []int

func (p pages) MergeAny(other any) (any, error) { return append(p, other.(pages)...), nil }

type resources []string

func (r resources) MergeAny(other any) (any, error) { return append(r, other.(resources)...), nil }

// Tracker's implementations live in other packages, each with its own
// state type: any is what the interface means, and steer cannot see past
// it.
type Tracker interface {
	StatusToTracker(status string) any
}

// Evaluator's result is a script's, whatever it computed.
type Evaluator interface {
	Eval(code string) (any, error)
}

type jsPage struct{ run func(string) (any, error) }

func (p jsPage) Eval(code string) (any, error) { return p.run(code) }

// sourceIDer has an implementation returning a string or a number by
// kind: no one type, and no type parameter, fits.
type sourceIDer interface {
	sourceID() any
}

type fileNode struct {
	path string
	id   uint64
}

func (n fileNode) sourceID() any {
	if n.path != "" {
		return n.path
	}
	return n.id
}

type keyNode struct{ key string }

func (n keyNode) sourceID() any { return n.key }

// Processor's implementations sit in one registry, each returning its
// own type: a type parameter cannot type the registry.
type Processor interface {
	Transform(raw []byte) any
}

type rawProcessor struct{}

func (rawProcessor) Transform(raw []byte) any { return string(raw) }

type sizeProcessor struct{}

func (sizeProcessor) Transform(raw []byte) any { return len(raw) }

var processors = map[string]Processor{"raw": rawProcessor{}, "size": sizeProcessor{}}

// Codec is the boundary where Typed[T] erases its T: the generic type is
// the implementation.
type Codec interface {
	Initial() any
}

type Typed[T any] struct{ Defaults T }

func (c Typed[T]) Initial() any { return c.Defaults }
