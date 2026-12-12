package errtext

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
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
}

// Text is the finding's message.
func (d Duplicate) Text() string {
	names := make([]string, len(d.Others))
	for i, o := range d.Others {
		names[i] = o.Qualified()
	}
	fix := "return or wrap it (fmt.Errorf(\"...: %w\", " + names[0] + ")) instead of declaring a second"
	if d.Exported {
		fix = "keep one and have the other package return or wrap it instead of declaring its own"
	}
	return fmt.Sprintf("%s has the message %q of %s: errors.Is against one never matches the other; %s",
		d.Name, d.Message, strings.Join(names, ", "), fix)
}

// Duplicates is the sentinels of all that share their message with an
// exported sentinel of another package, in the order of all. Two
// unexported sentinels with one message are not duplicates: no caller
// outside their packages can match either, so only the text repeats.
func Duplicates(all []Declared) []Duplicate {
	byMsg := map[string][]Declared{}
	for _, d := range all {
		byMsg[Normalize(d.Message)] = append(byMsg[Normalize(d.Message)], d)
	}
	var out []Duplicate
	for _, d := range all {
		var others []Declared
		for _, o := range byMsg[Normalize(d.Message)] {
			if o.Pkg != d.Pkg && o.Exported {
				others = append(others, o)
			}
		}
		if len(others) == 0 {
			continue
		}
		sort.Slice(others, func(i, j int) bool { return others[i].Qualified() < others[j].Qualified() })
		out = append(out, Duplicate{Declared: d, Others: others})
	}
	return out
}
