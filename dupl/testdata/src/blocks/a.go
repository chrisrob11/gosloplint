package fixture

import (
	"strconv"
	"strings"
)

type logger struct{}

func (logger) Named(string) logger       { return logger{} }
func (logger) Warn(string, ...string)    {}
func log() logger                        { return logger{} }
func field(k, v string) string           { return k + v }
func fields(k string, v []string) string { return k + strings.Join(v, ",") }

type token struct {
	text, file string
	line       int
	imports    []string
}

// parseRange holds two blocks of one shape, one statement each: a block
// copied, which a parseIndex helper should hold.
func parseRange(tok token, start, end string, argCount int) (bool, int, int) {
	var (
		startIndex = 0
		endIndex   = argCount
		err        error
	)
	if start != "" {
		startIndex, err = strconv.Atoi(start)
		if err != nil {
			log().Named("caddyfile").Warn(
				"Variadic placeholder "+tok.text+" has an invalid start index",
				field("file", tok.file+":"+strconv.Itoa(tok.line)), fields("import_chain", tok.imports))
			return false, 0, 0
		}
	}
	if end != "" { // want `lines 39-47 duplicate lines 30-38 of a.go \(parseRange\)`
		endIndex, err = strconv.Atoi(end)
		if err != nil {
			log().Named("caddyfile").Warn(
				"Variadic placeholder "+tok.text+" has an invalid end index",
				field("file", tok.file+":"+strconv.Itoa(tok.line)), fields("import_chain", tok.imports))
			return false, 0, 0
		}
	}
	return true, startIndex, endIndex
}

type totals struct{ a, b, c, d, e, f, g, h, i, j, k, l int }

// add and merge hold one list of one shape each: two functions, so the
// second is a copy of the first.
func (t totals) add(o totals) totals {
	t.a += o.a
	t.b += o.b
	t.c += o.c
	t.d += o.d
	t.e += o.e
	t.f += o.f
	t.g += o.g
	t.h += o.h
	t.i += o.i
	t.j += o.j
	t.k += o.k
	t.l += o.l
	return t
}

func (t totals) merge(o totals) totals {
	t.a += o.a // want `lines 72-83 duplicate lines 56-64 of a.go \(totals.add\)`
	t.b += o.b
	t.c += o.c
	t.d += o.d
	t.e += o.e
	t.f += o.f
	t.g += o.g
	t.h += o.h
	t.i += o.i
	t.j += o.j
	t.k += o.k
	t.l += o.l
	return t
}
