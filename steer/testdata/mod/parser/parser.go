// Package parser's Parser is implemented again in package lint, which
// imports it: NewParser is not reported.
package parser

type Parser interface{ Parse(s string) int }

type pql struct{}

func (pql) Parse(s string) int { return len(s) }

func NewParser() Parser { return pql{} }
