package fixture

import (
	"errcode"
	lg "log/slog"
	"other"
)

type Code int

const (
	TooLarge Code = iota + 1
	Failed
	Split
	Quoted
	Optional
	Both
	NoMessage
	Positional
	FromVar
	Missing
)

var message = "{x}"

var codes = errcode.Table[Code]{
	TooLarge:   {Name: "too_large", Message: "{size} > {limit} bytes"},
	Failed:     {Name: "failed", Message: "{op} {key}: {err}"},
	Split:      {Name: "split", Message: "{got} of " + `{want}`},
	Quoted:     {Name: "quoted", Message: "{name:q} at {key}"},
	Optional:   {Name: "optional", Message: "{op}[ {key}]: {size}[: {err}]"},
	Both:       {Name: "both", Message: "{limit}[ of {limit}] {got}"},
	NoMessage:  {Name: "no_message"},
	Positional: {"positional", "{x}"},
	FromVar:    {Name: "from_var", Message: message},
}

func keyAttr(key []byte) lg.Attr { return lg.String("key", string(key)) }

func varKey(k string) lg.Attr { return lg.String(k, "") }

func twoStatements() lg.Attr {
	a := lg.String("key", "")
	return a
}

func reports(key []byte, n int) []error {
	return []error{
		codes.New(TooLarge, "", nil, lg.Int("size", n)),                                        // want `codes.New passes no field "limit" for its template's placeholder`
		codes.New(TooLarge, "", nil, lg.Int("size", n), lg.Int("limit", 1), lg.Int("more", 2)), // want `codes.New passes field "more", which its template "\{size\} > \{limit\} bytes" has no placeholder for`
		codes.New(TooLarge, "", nil, lg.Int("sise", n), lg.Int("limit", 1)),                    // want `passes no field "size"` `passes field "sise"`
		codes.New(Failed, "", nil, lg.Int("key", 1), keyAttr(key)),                             // want `codes.New passes field "key" twice`
		codes.New(Failed, "", nil, lg.String("op", "x"), keyAttr(key)),                         // want `passes field "op", which its template`
		codes.New(Quoted, "", nil, keyAttr(key)),                                               // want `passes no field "name"`
		codes.New(Optional, "", nil, keyAttr(key)),                                             // want `passes no field "size"`
		codes.New(Both, "", nil, lg.Int("limit", n)),                                           // want `passes no field "got"`
		codes.New(NoMessage, "", nil, lg.Int("extra", 1)),                                      // want `passes field "extra"`
		codes.New(Split, "", nil, lg.Uint64("got", 1)),                                         // want `passes no field "want"`
	}
}

func clean(key []byte, n int, c Code, attrs []lg.Attr, k string) []error {
	return []error{
		codes.New(TooLarge, "", nil, lg.Int("size", n), lg.Int("limit", 9)),
		codes.New(Failed, "get", nil, keyAttr(key)),
		codes.New(Split, "", nil, lg.Uint64("got", 1), lg.Int64("want", 2)),
		codes.New(Quoted, "", nil, lg.String("name", ""), keyAttr(key)),
		codes.New(Optional, "", nil, keyAttr(key), lg.Int("size", n)),
		codes.New(Optional, "", nil, lg.Int("size", n)),
		codes.New(Both, "", nil, lg.Int("limit", n), lg.Int("got", n)),
		codes.New(NoMessage, "", nil),
		// Nothing can be known for sure about the calls below.
		codes.New(c, "", nil),                                    // not a constant code
		codes.New(Missing, "", nil, lg.Int("x", 1)),              // no entry
		codes.New(Positional, "", nil, lg.Int("y", 1)),           // positional entry
		codes.New(FromVar, "", nil, lg.Int("y", 1)),              // template not constant
		codes.New(TooLarge, "", nil, attrs...),                   // spread
		codes.New(TooLarge, "", nil, lg.Int(k, n)),               // key not constant
		codes.New(TooLarge, "", nil, varKey(k)),                  // helper with a variable key
		codes.New(TooLarge, "", nil, twoStatements()),            // helper of two statements
		codes.New(TooLarge, "", nil, lg.Group("size"), attrs[0]), // not a field constructor
		codes.Wrap(TooLarge, lg.Int("size", n)),                  // not the constructor
		other.Codes.New(other.Shared, "", nil),                   // another package's table
		local().New(TooLarge, "", nil),                           // not a variable
		lits.New(TooLarge, "", nil),                              // not a map literal
	}
}

func local() errcode.Table[Code] { return codes }

var lits = make(errcode.Table[Code])
