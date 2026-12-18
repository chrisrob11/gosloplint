package lint

import "example.com/mod/parser"

// strict is a second Parser.
type strict struct{ p parser.Parser }

func (s strict) Parse(in string) int { return s.p.Parse(in) + 1 }
