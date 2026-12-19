package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// Sentinel is a package-level error variable declared from a constant
// message: errors.New("msg"), or fmt.Errorf("msg") with no other argument.
type Sentinel struct {
	Name     string
	Exported bool
	Message  string
	Pos      token.Pos
}

// Sentinels is the sentinels declared in files, but for those in test
// files and generated files, in the order they are declared.
func Sentinels(fset *token.FileSet, files []*ast.File, info *types.Info) []Sentinel {
	var out []Sentinel
	for _, f := range files {
		if ast.IsGenerated(f) || testapi.IsTestFile(fset, f) {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				if len(vs.Names) != len(vs.Values) {
					continue
				}
				for i, id := range vs.Names {
					if msg, ok := message(info, vs.Values[i]); ok && id.Name != "_" {
						out = append(out, Sentinel{Name: id.Name, Exported: id.IsExported(), Message: msg, Pos: id.Pos()})
					}
				}
			}
		}
	}
	return out
}

// message is the constant message e declares an error with, by
// errors.New or by fmt.Errorf with a format and nothing else.
func message(info *types.Info, e ast.Expr) (string, bool) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	fn, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok || fn.Pkg() == nil {
		return "", false
	}
	if name := fn.Pkg().Path() + "." + fn.Name(); name != "errors.New" && name != "fmt.Errorf" {
		return "", false
	}
	tv := info.Types[call.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String || Normalize(constant.StringVal(tv.Value)) == "" {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// Normalize is msg in lower case without surrounding space or trailing
// punctuation, so "Not found." and "not found" are one message.
func Normalize(msg string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(msg)), ".!: ")
}

// Declared is a sentinel with the import path of its package.
type Declared struct {
	Pkg string
	Sentinel
}

// Qualified is the sentinel's name qualified by its import path.
func (d Declared) Qualified() string { return d.Pkg + "." + d.Name }

// Duplicate is a sentinel whose message an exported sentinel of another
// package declares too: errors.Is against one never matches the other.
type Duplicate struct {
	Declared
	// Others are the exported sentinels of other packages with its
	// message, sorted by Qualified.
	Others []Declared
	// Keep is the qualified name of the one to keep, when one package
	// already imports the other's, directly or not: the imported one, which
	// the importer can return or wrap without an import cycle. "" when
	// neither does.
	Keep string
	// Homes are packages that each of them already imports, where one
	// declaration would serve, when none imports another's.
	Homes []string
}

// Text is the finding's message.
func (d Duplicate) Text() string {
	names := make([]string, len(d.Others))
	for i, o := range d.Others {
		names[i] = o.Qualified()
	}
	fix := "return or wrap it (fmt.Errorf(\"...: %w\", " + names[0] + ")) instead of declaring a second"
	switch {
	case !d.Exported && d.Keep == d.Qualified():
		fix = "its package already depends on this one, so export this one and have that package return or wrap it " +
			"instead of declaring its own"
	case !d.Exported:
	case d.Keep == d.Qualified():
		fix = "keep this one, whose package the other's already depends on, and have the other package return or wrap it " +
			"instead of declaring its own"
	case d.Keep != "":
		fix = "keep " + d.Keep + ", whose package this one already depends on, and return or wrap it here instead of declaring " + d.Name
	case len(d.Homes) > 0:
		fix = "neither package imports the other, so declare it once in a package both already import (" + strings.Join(d.Homes, ", ") +
			") and have each return or wrap that one"
	default:
		fix = "neither package imports the other, so declare it once in a package both can import, and have each return or wrap that one"
	}
	if slices.Contains(generic, Normalize(d.Message)) {
		fix = "the message does not say of what: if both mean one condition, " + fix +
			"; if not, have each message name its own (\"session not found\"), so a log tells them apart"
	}
	return fmt.Sprintf("%s has the message %q of %s: errors.Is against one never matches the other; %s",
		d.Name, d.Message, strings.Join(names, ", "), fix)
}

// genericWords is the most words of a generic message: "invalid size" and
// "not a regular file" are said by many producers that never meet.
const genericWords = 4

// Related reports whether an error of package pkg can meet sentinel o: one
// package imports the other, or a package that matches o with errors.Is
// imports pkg (or is it), so an errors.Is against o could be handed pkg's
// error.
type Related func(pkg string, o Declared) bool

// Mixed reports whether one package matches both a and b with errors.Is:
// its callers mix the two sentinels.
type Mixed func(a, b Declared) bool

// Duplicates is the sentinels of all that share their message with an
// exported sentinel of another package, in the order of all. Not
// duplicates, of a generic message (genericWords or fewer): an unexported
// one and one related says it never meets, and two exported ones of
// public packages that mixed says no package matches together, or whose
// message names no subject ("not found"), as each is its package's API and
// merging them breaks callers for no gain. A nil
// related or mixed takes every two to meet.
func Duplicates(all []Declared, related Related, mixed Mixed) []Duplicate {
	byMsg := map[string][]Declared{}
	for _, d := range all {
		byMsg[Normalize(d.Message)] = append(byMsg[Normalize(d.Message)], d)
	}
	var out []Duplicate
	for _, d := range all {
		var others []Declared
		short := words(Normalize(d.Message)) <= genericWords
		for _, o := range byMsg[Normalize(d.Message)] {
			if o.Pkg == d.Pkg || !o.Exported {
				continue
			}
			switch {
			case !short:
			case !d.Exported && related != nil && !related(d.Pkg, o):
				continue
			case d.Exported && public(d.Pkg) && public(o.Pkg) &&
				(slices.Contains(generic, Normalize(d.Message)) || mixed != nil && !mixed(d, o)):
				continue
			}
			others = append(others, o)
		}
		if len(others) == 0 {
			continue
		}
		sort.Slice(others, func(i, j int) bool { return others[i].Qualified() < others[j].Qualified() })
		out = append(out, Duplicate{Declared: d, Others: others})
	}
	return out
}

// public reports whether pkg is importable from outside its module: no
// element of its path is internal.
func public(pkg string) bool {
	return !slices.Contains(strings.Split(pkg, "/"), "internal")
}
