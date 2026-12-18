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
	Send(prompt string) (any, error)   // want `returns-any: Runner.Send returns any, and 2 types implement Runner here: make the interface generic over the result \(Runner\[R any\], with R in place of any\)`
	Append(conv []any, resp any) []any // want `returns-any: Runner.Append returns \[\]any, and 2 types implement Runner here`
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
