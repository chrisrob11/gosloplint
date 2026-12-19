package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Messages is the fact errtext exports for each package: what an importer
// can match an error's text against instead.
type Messages struct {
	// Module is the path of the package's module; "" when the driver
	// does not say.
	Module string
	// Sentinels are the package's exported sentinels, which an importer
	// matches with errors.Is.
	Sentinels []Named
	// Built is the literal text, folded, of the errors the package builds,
	// outside the standard library: a package of the same module that
	// matches it is matching its own module's wording.
	Built []string
	// Local is set for a package of a main module or of one replaced by a
	// directory: a module of the same repository, whose wording is as
	// much its own as its module's.
	Local bool
	// Carriers are the exported error types and sentinels that carry a
	// text no sentinel's message is.
	Carriers []Carrier
}

// Builder marks a function that builds an error from its first parameter,
// a format or a message, as errfmt.Errorf(format string, a ...any) error
// does, passing format to fmt.Errorf: a call of one with a constant first
// argument builds that text, as a call of fmt.Errorf does.
type Builder struct{}

// AFact marks Builder as an analysis fact.
func (*Builder) AFact() {}

func (*Builder) String() string { return "builds errors" }

// exportBuilders exports Builder for each function of pass's files that
// passes its first parameter, a string, to errors.New, fmt.Errorf or a
// Builder as the message or format, and returns error. Test files and
// generated files are not read.
func exportBuilders(pass *analysis.Pass) {
	info := pass.TypesInfo
	for changed := true; changed; {
		changed = false
		for _, f := range pass.Files {
			if ast.IsGenerated(f) || testapi.IsTestFile(pass.Fset, f) {
				continue
			}
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn, ok := info.Defs[fd.Name].(*types.Func)
				if !ok || isBuilder(pass, fn) || !returnsError(fn.Signature()) {
					continue
				}
				params := fn.Signature().Params()
				if params.Len() == 0 || !types.Identical(params.At(0).Type().Underlying(), types.Typ[types.String]) {
					continue
				}
				if passesOn(pass, fd.Body, params.At(0)) {
					pass.ExportObjectFact(fn, &Builder{})
					changed = true
				}
			}
		}
	}
}

// passesOn reports whether body calls errors.New, fmt.Errorf or a Builder
// with param as its first argument.
func passesOn(pass *analysis.Pass, body *ast.BlockStmt, param *types.Var) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found || len(call.Args) == 0 {
			return !found
		}
		fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
		id := identOf(call.Args[0])
		found = ok && id != nil && pass.TypesInfo.Uses[id] == param && (stdBuilder(fn) || isBuilder(pass, fn))
		return !found
	})
	return found
}

// stdBuilder reports whether fn is errors.New or fmt.Errorf.
func stdBuilder(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return false
	}
	name := fn.Pkg().Path() + "." + fn.Name()
	return name == "errors.New" || name == "fmt.Errorf"
}

// isBuilder reports whether fn carries the Builder fact.
func isBuilder(pass *analysis.Pass, fn *types.Func) bool {
	return pass.ImportObjectFact(fn, new(Builder))
}

// returnsAnError reports whether sig's one result is an error: error, or
// a type that implements it (plainError(msg string) *inputError). The
// string constants such a call is given are the texts of the error it
// builds, as pkgerrors.Wrap(err, "open config") and status.Error(code,
// "quota exhausted") build theirs.
func returnsAnError(sig *types.Signature) bool {
	if sig.Results().Len() != 1 {
		return false
	}
	return types.Implements(sig.Results().At(0).Type(), errorType)
}

// returnsError reports whether sig's one result is error.
func returnsError(sig *types.Signature) bool {
	return sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup("error").Type())
}

// Named is a sentinel's name and message.
type Named struct{ Name, Message string }

// AFact marks Messages as an analysis fact.
func (*Messages) AFact() {}

func (m *Messages) String() string {
	names := make([]string, len(m.Sentinels))
	for i, s := range m.Sentinels {
		names[i] = s.Name
	}
	return fmt.Sprintf("sentinels %v built %q", names, m.Built)
}

// minText is the shortest text looked for in a message of the package's
// own sentinels, and the shortest built piece kept.
const minText = 6

// minWords is the fewest words a text needs to name one error of another
// package, or one place this module builds: "not found" and "already
// exists" are in the messages of many producers, "no rows in result set"
// in one.
const minWords = 3

func words(s string) int { return len(strings.Fields(s)) }

// exportMessages exports the fact of pass's package, given its sentinels
// and the texts it builds, unless it has nothing to say.
func exportMessages(pass *analysis.Pass, sentinels []Sentinel, built []string) {
	m := &Messages{Module: modulePath(pass), Local: localModule(pass)}
	if !stdPackage(pass.Pkg) {
		m.Carriers = carriers(pass.Fset, pass.Files, pass.TypesInfo, pass.Pkg, true)
	}
	for _, s := range sentinels {
		if s.Exported {
			m.Sentinels = append(m.Sentinels, Named{s.Name, s.Message})
		}
	}
	if first, _, _ := strings.Cut(pass.Pkg.Path(), "/"); m.Module != "" || strings.Contains(first, ".") {
		m.Built = built
	}
	if len(m.Sentinels) > 0 || len(m.Built) > 0 || len(m.Carriers) > 0 {
		pass.ExportPackageFact(m)
	}
}

// localModule reports whether pass's package is of a main module or of
// one replaced by a directory, as a repository's other modules are.
func localModule(pass *analysis.Pass) bool {
	m := pass.Module
	return m != nil && (m.Main || m.Replace != nil && m.Replace.Version == "")
}

// modulePath is the path of pass's module: "" in the standard library, or
// when the driver does not say.
func modulePath(pass *analysis.Pass) string {
	if pass.Module == nil {
		return ""
	}
	return pass.Module.Path
}

// builtTexts is the literal pieces, folded, of the errors files build: the
// message of errors.New, the format of fmt.Errorf or of a function builder
// reports (errfmt.Errorf), split at its verbs, each string constant given
// to another call returning an error (plainError("budget_exhausted")), and
// each string literal in an Error method. formatted is the pieces of the
// formats with a verb, whose errors no sentinel can be. Test files and
// generated files are not read.
func builtTexts(fset *token.FileSet, files []*ast.File, info *types.Info, builder func(*types.Func) bool) (built, formatted []string) {
	seen, verbs := map[string]bool{}, map[string]bool{}
	add := func(s string) {
		ps := pieces(s)
		for _, p := range ps {
			if len(p) >= minText {
				seen[p] = true
			}
			if len(ps) > 1 && p != "" {
				verbs[p] = true
			}
		}
	}
	for _, f := range files {
		if ast.IsGenerated(f) || testapi.IsTestFile(fset, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Body != nil && n.Name.Name == "Error" && formatter(n) {
					ast.Inspect(n.Body, func(x ast.Node) bool {
						if lit, ok := x.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							add(constant.StringVal(constant.MakeFromLiteral(lit.Value, lit.Kind, 0)))
						}
						return true
					})
				}
			case *ast.CallExpr:
				fn, ok := typeutil.Callee(info, n).(*types.Func)
				if !ok || fn.Pkg() == nil || len(n.Args) == 0 {
					break
				}
				if tv := info.Types[n.Args[0]]; (stdBuilder(fn) || builder(fn)) && tv.Value != nil && tv.Value.Kind() == constant.String {
					add(constant.StringVal(tv.Value))
				} else if returnsAnError(fn.Signature()) {
					for _, a := range n.Args {
						if tv := info.Types[a]; tv.Value != nil && tv.Value.Kind() == constant.String {
							add(constant.StringVal(tv.Value))
						}
					}
				}
			}
			return true
		})
	}
	return slices.Sorted(maps.Keys(seen)), slices.Sorted(maps.Keys(verbs))
}

// pieces is format split at its verbs, each piece folded.
func pieces(format string) []string {
	var out []string
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		switch {
		case format[i] != '%':
			b.WriteByte(format[i])
		case i+1 < len(format) && format[i+1] == '%':
			b.WriteByte('%')
			i++
		default:
			for i+1 < len(format) && strings.IndexByte("+-# 0123456789.*[]", format[i+1]) >= 0 {
				i++
			}
			i++
			out = append(out, fold(b.String()))
			b.Reset()
		}
	}
	return append(out, fold(b.String()))
}

// fold is s in lower case without surrounding space and punctuation, so a
// piece "json: unknown field " and a match "json: unknown field" are one.
func fold(s string) string {
	return strings.Trim(strings.ToLower(s), " \t\n.!:;,")
}

// builds reports whether piece, built by an error, is where text comes
// from: it holds the whole of text, of minWords or more ("file not found"
// says nothing of a match on "executable file not found"), or text opens
// with it and goes on into the value formatted after it ("key not found:
// repo_id" of "key not found: %s"), or they are one code of minText or
// more, a word joined by _, -, . or / ("external_read_budget_exhausted"),
// which no other producer spells. A plain word ("removing") is not one:
// many formats start with it.
func builds(piece, text string) bool {
	return words(text) >= minWords && strings.Contains(piece, text) ||
		words(piece) >= minWords && strings.HasPrefix(text, piece) && !wordByte(text[len(piece)]) ||
		piece == text && len(text) >= minText && words(text) == 1 && strings.ContainsAny(text, "_-./")
}

// minWordOf is the shortest text wordOf finds in a piece.
const minWordOf = 4

// wordOf reports whether text, of minWordOf letters or more, is whole
// words of piece: "exceeds" and "limit" of "archive exceeds %d MiB limit".
// It is asked only of the pieces of the formats with verbs of the package
// that matches the text: its own errors, which no sentinel can be.
func wordOf(piece, text string) bool {
	if len(text) < minWordOf {
		return false
	}
	for i := 0; ; {
		j := strings.Index(piece[i:], text)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(text)
		if (start == 0 || !wordByte(piece[start-1])) && (end == len(piece) || !wordByte(piece[end])) {
			return true
		}
		i = start + 1
	}
}

// wordByte reports whether b is part of a word: a letter, digit or _.
func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
