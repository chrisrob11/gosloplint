package comment

import (
	"fmt"
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// docFix says what to cut and what to keep in cg, a block over its limit
// outside every function body, by what it documents.
func docFix(pass *analysis.Pass, d docs, cg *ast.CommentGroup) string {
	if other := fused(pass, d, cg); other != "" {
		return other
	}
	switch k := d.kinds[cg]; {
	case d.sections[cg]:
		return "it is attached to no declaration; keep what the group's members share (a contract, an invariant) " +
			"and move the rest to the type's doc or to the members it is about"
	case k == KindFile:
		return "it is attached to no declaration; make what matters the doc comment of the declaration it explains, or the package doc, " +
			"move reference detail (a format, how another program behaves) to a doc page and link it, and cut the rest"
	case k == KindInline:
		return "cut what restates the lines beside it and keep what a reader changing them must know; put what is about one line on " +
			"that line, and move sources and detail to the doc comment of the declaration it sits in, or to a doc page it links"
	case k == KindField:
		return fieldFix(d, cg)
	case k == KindPackage:
		return "keep what the package is for and where to start; move reference detail to a doc page and link it"
	case k == KindType:
		return typeFix(d.nodes[cg]) + ordered(cg)
	case k == KindValue && funcVar(pass, d.nodes[cg]) == nil:
		return valueFix(d.nodes[cg]) + ordered(cg)
	}
	return funcFix(pass, d.nodes[cg], cg) + ordered(cg) + exampled(cg)
}

// funcVar is the name of the one variable n declares, when it holds a
// function (var now = time.Now, a seam for tests), whose doc is a function's;
// nil for any other value.
func funcVar(pass *analysis.Pass, n ast.Node) *ast.Ident {
	if g, ok := n.(*ast.GenDecl); ok && len(g.Specs) == 1 {
		n = g.Specs[0]
	}
	vs, ok := n.(*ast.ValueSpec)
	if !ok || len(vs.Names) != 1 {
		return nil
	}
	obj := pass.TypesInfo.Defs[vs.Names[0]]
	if obj == nil {
		return nil
	}
	if _, ok := obj.Type().Underlying().(*types.Signature); !ok {
		return nil
	}
	return vs.Names[0]
}

// errorName matches the name of an error value or an error type.
var errorName = regexp.MustCompile(`\b(?:Err[A-Z]\w*|[A-Z]\w*Error)\b`)

// contract is what to do with a doc that is all contract: no history to cut
// and nothing to move. A list says each rule in a line of its own, and the
// lines that open its items are not counted.
func contract(cg *ast.CommentGroup) string {
	errs := map[string]bool{}
	for _, e := range errorName.FindAllString(cg.Text(), -1) {
		errs[e] = true
	}
	out := "; if every line left is contract, make it a list, a line to a rule: the lines that open an item are not counted"
	if len(errs) >= 3 {
		out = "; what one error means goes to that error's doc, and a list here names them: the lines that open an item are not counted"
	}
	return out
}

// exampled is what to keep of a doc that shows how to call what it documents:
// godoc prints the block, and callers copy it.
func exampled(cg *ast.CommentGroup) string {
	if !strings.Contains(cg.Text(), "\n\t") {
		return ""
	}
	return "; keep one example of the call, the one callers copy"
}

// funcFix is docFix for the doc of a function or an interface method: its
// contract, in the terms its signature has. One that takes a testing type
// has no contract but what it proves.
func funcFix(pass *analysis.Pass, n ast.Node, cg *ast.CommentGroup) string {
	var name *ast.Ident
	method := false
	switch n := n.(type) {
	case *ast.FuncDecl:
		name, method = n.Name, n.Recv != nil
	case *ast.Field:
		name, method = n.Names[0], true
	default:
		name = funcVar(pass, n)
	}
	var sig *types.Signature
	if obj := pass.TypesInfo.Defs[name]; obj != nil {
		sig, _ = obj.Type().(*types.Signature)
	}
	if sig == nil {
		return "trim it to the contract a caller needs; " + cutFunc
	}
	test := strings.HasSuffix(pass.Fset.Position(name.Pos()).Filename, "_test.go")
	if test && !method && testFunc(name.Name) || takesTesting(sig) {
		return "say what behaviour the test proves and why it matters; cut the history, which belongs in the commit message, " +
			"and the steps the body already shows"
	}
	var keep []string
	results := sig.Results().Len()
	fails := results > 0 && types.Identical(sig.Results().At(results-1).Type(), errorType)
	if fails {
		results--
	}
	if results > 0 {
		keep = append(keep, "what it returns")
	} else if !fails {
		keep = append(keep, "what it changes")
	}
	if fails {
		keep = append(keep, "its errors")
	}
	if takesNil(sig) {
		keep = append(keep, "what nil does")
	}
	if method {
		keep = append(keep, "whether it is safe for concurrent use")
	}
	return "trim it to the contract: " + strings.Join(keep, ", ") + "; " + cutFunc + contract(cg) + grouped(sig)
}

// grouped is where the docs of a long parameter list go.
func grouped(sig *types.Signature) string {
	const many = 6
	if n := sig.Params().Len(); n >= many {
		return fmt.Sprintf("; its %d parameters, where you can change every caller, fit a struct whose fields carry their own docs", n)
	}
	return ""
}

// cutFunc is what the doc of a function does not need.
const cutFunc = "cut what restates the name or signature or recounts history, move why the body does a thing to the lines that do it, " +
	"and reference detail to the package doc or a doc page"

// testFunc reports whether name is that of a function go test runs.
func testFunc(name string) bool {
	for _, p := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// takesTesting reports whether a parameter of sig is a *testing.T, B or F,
// or a testing.TB.
func takesTesting(sig *types.Signature) bool {
	for v := range sig.Params().Variables() {
		if testingType(v.Type()) {
			return true
		}
	}
	return false
}

// testingType reports whether t is a *testing.T, B or F, or a testing.TB.
func testingType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" && n.Obj().Name() != "M"
}

// takesNil reports whether a parameter of sig may be nil: a pointer, a
// function or a map, a slice being as good empty, and an interface seldom
// meant to be.
func takesNil(sig *types.Signature) bool {
	for v := range sig.Params().Variables() {
		switch v.Type().Underlying().(type) {
		case *types.Pointer, *types.Signature, *types.Map:
			return true
		}
	}
	return false
}

// typeFix is docFix for a type's doc: what a value is, and what its members'
// docs say better.
func typeFix(n ast.Node) string {
	const cut = "; cut what restates the fields or recounts history, and move reference detail to the package doc or a doc page"
	var typ ast.Expr
	switch n := n.(type) {
	case *ast.TypeSpec:
		typ = n.Type
	case *ast.GenDecl:
		if len(n.Specs) == 1 {
			typ = n.Specs[0].(*ast.TypeSpec).Type
		}
	}
	switch typ.(type) {
	case *ast.InterfaceType:
		return "say what an implementation stands for and what every one must guarantee; move what is about one method to that method's doc" + cut
	case *ast.StructType:
		return "say what a value of it is, the invariant its fields keep together and what its zero value does; " +
			"move what is about one field to that field's doc" + cut
	case *ast.FuncType:
		return "say when a function of this type is called, what it is given and what it must return, and what a nil one means" + cut
	case nil:
		return "say what the types share, and move what is about one of them to that type's doc" + cut
	}
	return "say what a value of it is, the values it takes and what its zero value means; move what is about one value to that value's doc" + cut
}

// valueFix is docFix for the doc of a constant or a variable, or of a group
// of them.
func valueFix(n ast.Node) string {
	if g, ok := n.(*ast.GenDecl); ok && len(g.Specs) > 1 {
		return "say what the group shares, and move what is about one member to a comment on that member; cut the history, " +
			"and move reference detail to the package doc or a doc page"
	}
	return "say what it holds, its unit and why it has this value; move what is about one entry of it to a comment on that entry, " +
		"and how it is used to the code that uses it; cut the history"
}

// ordered is what to keep of a doc that numbers its steps: an order is a
// contract, or the argument for one.
func ordered(cg *ast.CommentGroup) string {
	n := 0
	for l := range strings.Lines(cg.Text()) {
		if numbered.MatchString(strings.TrimSpace(l)) {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return "; keep its numbered steps and the reason for their order, and cut the prose that repeats them"
}

// fieldFix is docFix for a struct field's doc.
func fieldFix(d docs, cg *ast.CommentGroup) string {
	fd, _ := d.nodes[cg].(*ast.Field)
	if also := sharing(d, cg, fd); len(also) > 0 {
		return "it documents " + strings.Join(also, ", ") + " at once: give each field its own line or two, on the field, " +
			"saying what it holds and what its zero value means"
	}
	text := cg.Text()
	switch {
	case slices.ContainsFunc(cg.List, func(c *ast.Comment) bool { return marker.MatchString(strings.TrimPrefix(c.Text, "//")) }):
		return "it is the description the generated API schema shows, so it stays on the field with its markers: " +
			"say what to set, the default and what leaving it out means, and move how the controller acts on it to the code that does"
	case bitwise.MatchString(text):
		return "keep what each bit or value encodes, which only the field can say; move how it is computed or used to the code that does it"
	case syntaxDoc.MatchString(text), tagged(fd) && configDoc.MatchString(text):
		return "say what the field holds, its unit and what its zero value means; move user-facing configuration docs " +
			"(syntax, examples, every accepted value) to the type's doc or a doc page and link it" + generated(fd)
	}
	return "say what the field holds, its unit, what its zero value means, and the rule a writer must keep or the case a reader gets wrong; " +
		"move how the code uses it to that code, and what it has in common with other fields to the type's doc" + generated(fd)
}

// generated is what to do with the doc of a field a file or a request sets
// where a program prints it: moved off the field, it is lost there.
func generated(fd *ast.Field) string {
	if !tagged(fd) {
		return ""
	}
	return "; where a generator prints this comment as the field's reference (config docs, an API schema), keep on the field all that its " +
		"user needs, and if that is over the limit, exempt it, naming the generator"
}

// tagged reports whether fd has a struct tag: a file, a request or a
// database sets it by name.
func tagged(fd *ast.Field) bool { return fd != nil && fd.Tag != nil }

// bitwise matches the doc of a field that encodes: a bitmask, a packed value.
var bitwise = regexp.MustCompile(`(?i)\bbit ?(?:mask|field|set|s)?\b|\bencod(?:es|ed|ing)\b|\bpacked\b`)

// syntaxDoc matches the doc of a field that teaches how to write its value.
var syntaxDoc = regexp.MustCompile(`(?i)\b(?:syntax|accept(?:s|ed)|valid values|supported values|yaml|toml)\b`)

// configDoc matches the doc of a field a user sets, once its tag says that a
// file holds it.
var configDoc = regexp.MustCompile(`(?i)\b(?:for example|examples?|e\.g|defaults?|config(?:uration)?|format|flag)\b`)

// sharing are the names of the fields the doc of fd documents, when more
// than one: those it names, of one field list or of the fields on the lines
// right below with no doc of their own.
func sharing(d docs, cg *ast.CommentGroup, fd *ast.Field) []string {
	if fd == nil {
		return nil
	}
	words := map[string]bool{}
	for _, w := range goName.FindAllString(cg.Text(), -1) {
		words[w] = true
	}
	var out []string
	add := func(fd *ast.Field) bool {
		n := len(out)
		for _, id := range fd.Names {
			if words[id.Name] {
				out = append(out, id.Name)
			}
		}
		return len(out) > n
	}
	if !add(fd) {
		return nil
	}
	list := d.siblings[fd]
	for _, next := range list[slices.Index(list, fd)+1:] {
		if next.Doc != nil || !add(next) {
			break
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// fused is the fix for a doc that holds another declaration's doc too, with
// no blank line or declaration between: a line of it opens with the name of
// a declaration of the package that has no doc, as a doc comment opens, and
// another opens with its own declaration's name. "" for any other.
func fused(pass *analysis.Pass, d docs, cg *ast.CommentGroup) string {
	own := declName(d.nodes[cg])
	if own == "" || len(cg.List) < 2 {
		return ""
	}
	if first, rest, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(cg.List[0].Text, "//")), " "); first != own &&
		docVerb.MatchString(rest) && undocumented(pass, first) && !opensWith(cg, own) {
		return fmt.Sprintf("it is the doc of %s, which has none: move it there, and give %s a doc of its own", first, own)
	}
	mine, theirs, other := 0, 0, ""
	for i, c := range cg.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if i > 0 && !endsSentence(cg.List[i-1].Text) {
			continue
		}
		word, rest, _ := strings.Cut(text, " ")
		switch {
		case !docVerb.MatchString(rest):
		case word == own && mine == 0:
			mine = pass.Fset.Position(c.Pos()).Line
		case word != own && other == "" && undocumented(pass, word):
			theirs, other = pass.Fset.Position(c.Pos()).Line, word
		}
	}
	if mine == 0 || other == "" {
		return ""
	}
	return fmt.Sprintf("it holds two declarations' docs: the one from line %d on is %s's, which has none: move it there, "+
		"and keep here what starts at line %d, on %s", theirs, other, mine, own)
}

// opensWith reports whether a sentence of cg that opens a line opens with
// name, as the doc of name does.
func opensWith(cg *ast.CommentGroup, name string) bool {
	for i, c := range cg.List {
		word, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(c.Text, "//")), " ")
		if word == name && (i == 0 || endsSentence(cg.List[i-1].Text)) {
			return true
		}
	}
	return false
}

// docVerb matches what follows the name a doc comment opens with.
var docVerb = regexp.MustCompile(`^(?:is|are|was|has|[a-z][a-z-]*s)\b`)

// endsSentence reports whether a comment line closes a sentence or is blank.
func endsSentence(text string) bool {
	text = strings.TrimSpace(strings.TrimPrefix(text, "//"))
	return text == "" || strings.HasSuffix(text, ".")
}

// declName is the name of what n, a function, a type or a value alone in
// its declaration, declares; "" for any other.
func declName(n ast.Node) string {
	switch n := n.(type) {
	case *ast.FuncDecl:
		return n.Name.Name
	case *ast.GenDecl:
		if len(n.Specs) != 1 {
			return ""
		}
		return declName(n.Specs[0])
	case *ast.TypeSpec:
		return n.Name.Name
	case *ast.ValueSpec:
		return n.Names[0].Name
	}
	return ""
}

// undocumented reports whether name is that of a declaration of the package
// with no doc comment: a function, a method, or a type or value that has a
// declaration of its own.
func undocumented(pass *analysis.Pass, name string) bool {
	found := false
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			if declName(decl) != name {
				continue
			}
			found = true
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Doc != nil {
					return false
				}
			case *ast.GenDecl:
				if decl.Doc != nil || decl.Specs != nil && specDoc(decl.Specs[0]) != nil {
					return false
				}
			}
		}
	}
	return found
}

// specDoc is the doc on a spec of its own.
func specDoc(s ast.Spec) *ast.CommentGroup {
	switch s := s.(type) {
	case *ast.TypeSpec:
		return s.Doc
	case *ast.ValueSpec:
		return s.Doc
	}
	return nil
}
