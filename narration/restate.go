package narration

import (
	"go/ast"
	"strings"
	"unicode"

	"golang.org/x/tools/go/analysis"
)

// synonyms maps a name's leading word to a verb, besides its own third-person
// form, that says the same thing.
var synonyms = map[string][]string{"reset": {"sets"}, "get": {"returns"}}

// filler are words that carry nothing a name's words do not.
var filler = map[string]bool{
	"the": true, "a": true, "an": true, "this": true, "that": true, "these": true, "those": true,
	"given": true, "its": true, "it": true, "of": true, "to": true, "for": true, "in": true, "on": true,
	"back": true, "zero": true, "relative": true, "key": true, "value": true, "specified": true, "again": true,
}

// restate reports each one-line doc comment of f that is "Name verb ...",
// where the verb is the name's leading word and the words after it are the
// name's own, or filler.
func restate(pass *analysis.Pass, f *ast.File) {
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Doc == nil || len(fn.Doc.List) != 1 {
			continue
		}
		text, ok := strings.CutPrefix(fn.Doc.List[0].Text, "// ")
		if !ok || isDirective(fn.Doc.List[0].Text) || !restates(fn.Name.Name, text) || nothingToAdd(fn) {
			continue
		}
		fix := "say what the name does not, or drop it"
		switch {
		case fn.Recv == nil && testFunc(fn.Name.Name) && strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go"):
			fix = "say what behaviour the test proves and why it matters, or drop the comment: a test needs no doc to say it tests"
		case fn.Name.IsExported():
			fix = "an exported name needs a doc, so say what the name does not: what nil or the zero value does, " +
				"the errors it returns, whether it is safe for concurrent use, its side effects"
		}
		pass.Report(analysis.Diagnostic{Pos: fn.Doc.Pos(), Category: Restate,
			Message: Restate + `: the comment restates the name ` + fn.Name.Name + `: ` + fix})
	}
}

// nothingToAdd reports whether fn is exported, takes and returns nothing and
// is one statement: HideCursor hides the cursor. Go wants a doc on an
// exported name, and the name is all there is to say.
func nothingToAdd(fn *ast.FuncDecl) bool {
	return fn.Name.IsExported() && fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 &&
		fn.Body != nil && len(fn.Body.List) == 1 && simple(fn.Body.List[0])
}

// simple reports whether s is one call, assignment or the like, holding no
// branch that could need saying.
func simple(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.ExprStmt, *ast.AssignStmt, *ast.IncDecStmt, *ast.SendStmt:
		return true
	}
	return false
}

// testFunc reports whether name is that of a function go test runs.
func testFunc(name string) bool {
	for _, p := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func restates(name, text string) bool {
	text, ok := strings.CutSuffix(strings.TrimSpace(text), ".")
	if !ok || strings.ContainsAny(text, ".,;:()[]\"`'/") {
		return false
	}
	fields := strings.Fields(text)
	if len(fields) < 2 || fields[0] != name {
		return false
	}
	nameWords := splitName(name)
	if len(nameWords) == 0 || !verbOf(nameWords[0], strings.ToLower(fields[1])) {
		return false
	}
	own := map[string]bool{}
	for _, w := range nameWords {
		own[stem(w)] = true
	}
	for _, w := range fields[2:] {
		w = strings.ToLower(w)
		if !filler[w] && !own[stem(w)] {
			return false
		}
	}
	return true
}

func verbOf(lead, verb string) bool {
	if verb == thirdPerson(lead) {
		return true
	}
	for _, s := range synonyms[lead] {
		if verb == s {
			return true
		}
	}
	return false
}

func thirdPerson(w string) string {
	switch {
	case strings.HasSuffix(w, "y") && len(w) > 1 && !strings.ContainsRune("aeiou", rune(w[len(w)-2])):
		return w[:len(w)-1] + "ies"
	case strings.HasSuffix(w, "s"), strings.HasSuffix(w, "sh"), strings.HasSuffix(w, "ch"), strings.HasSuffix(w, "x"), strings.HasSuffix(w, "z"):
		return w + "es"
	}
	return w + "s"
}

func stem(w string) string {
	if len(w) > 3 {
		return strings.TrimSuffix(w, "s")
	}
	return w
}

// splitName returns the lower-case words of a camel-case identifier: a new
// word starts at a capital after a lower-case letter or digit, and at the
// last capital of an acronym that a lower-case letter follows.
func splitName(name string) []string {
	r := []rune(name)
	var out []string
	start := 0
	for i := 1; i < len(r); i++ {
		boundary := unicode.IsUpper(r[i]) && (!unicode.IsUpper(r[i-1]) ||
			i+1 < len(r) && unicode.IsLower(r[i+1]))
		if boundary {
			out = append(out, strings.ToLower(string(r[start:i])))
			start = i
		}
	}
	return append(out, strings.ToLower(string(r[start:])))
}
