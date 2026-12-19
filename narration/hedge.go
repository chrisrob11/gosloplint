package narration

import (
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// hedgePhrases are the wordings of a comment that admits the code is a
// stand-in for the real thing. A bare "placeholder" is not one: it is a
// domain term.
var hedgePhrases = regexp.MustCompile(`(?i)\b(for simplicity|simplified version|in a real implementation|in production,? you(?:'d| would| should)|placeholder implementation|not yet implemented)`)

// cornerCut matches a sentence that says the code cuts a corner: "for
// simplicity, we just scan", "not implementing indexing for simplicity".
// Without one, "for simplicity" justifies a design choice ("a blockQuerier
// is used for simplicity", "short circuit for simplicity").
var cornerCut = regexp.MustCompile(`(?i)\b(?:just|we'll|we will|we'd|not (?:implement|handl|support)\w*|(?:do|does)(?:n't| not) (?:handle|support|implement|cover|check|track)|` +
	`skip\w*|ignor\w*|assum\w*|hard-?cod\w*|approximat\w*|naive\w*|for now|instead of|rather than)\b`)

// unused matches a sentence about a parameter the code does not use.
var unused = regexp.MustCompile(`(?i)\bunused\b`)

// later matches a sentence that keeps code for a need to come.
var later = regexp.MustCompile(`(?i)\bfor (?:future|later) (?:use|validation|work|support|expansion)\b|\bin the future\b|\bfuture (?:use|validation)\b`)

// sizing matches a sentence about a capacity hint, which "probably enough"
// rightly guesses at: nothing can test it.
var sizing = regexp.MustCompile(`(?i)\b(?:re)?alloc\w*|\bcapacity\b|\bcap\b|\bgrow\w*|\bpreallocat\w*|\bup front\b|\bsize hint\b`)

// temporaryPhrases are the wordings of a comment that says the code will
// change: "for now", "temporary workaround", "until we migrate".
var temporaryPhrases = regexp.MustCompile(`(?i)\b(for now(?:\b[^(]|$)|temporary (?:workaround|hack|fix|solution|measure|implementation|code|patch|stopgap|shim)(?:e?s)?\b|` +
	`temporarily (?:disabled|skipped|hard-?coded|stubbed|removed|commented out|turned off)|this is temporary|` +
	`until we (?:add|implement|support|migrate|fix|switch|move|finish|land|ship|refactor|replace|remove|drop|wire|port|upgrade|rewrite|clean up))`)

// uncertainPhrases are the wordings of a comment that guesses at what the
// code does. A "should" needs this, it, that or which before it: "Cleanup
// should work even if Provision fails" states a requirement.
var uncertainPhrases = regexp.MustCompile(`(?i)\b((?:this|it|that|which)(?: still| also| now)? should (?:work|be fine|be ok(?:ay)?|be safe|be enough|suffice)|` +
	`probably (?:fine|ok(?:ay)?|safe|works?|enough|not needed|unnecessary|redundant|correct|right)|` +
	`i think|i believe|i'm not sure|not sure (?:if|whether|why)|hopefully|seems to work)\b`)

// forNowSettled matches a sentence that says why a "for now" holds or what
// ends it: a reason, a condition, or an issue or link that tracks it.
var forNowSettled = regexp.MustCompile(`(?i)\b(?:because|since|until|unless|till|so that|in order to|as long as|while|pending|blocked (?:on|by)|once|as (?:it|they|this|that|there|we|the))\b|, so\b|#\d+|https?://|\bissues?\b|\bsee\b`)

// tracked matches a sentence naming what tracks a temporary state: an
// issue, a link, or a TODO with an owner.
var tracked = regexp.MustCompile(`(?i)#\d+|https?://|\bissues?\b|\bTODO\(\w+\)`)

// ownedTODO matches a TODO with an owner, which tracks a "for now" anywhere
// in its block: "For now. TODO(bep)".
var ownedTODO = regexp.MustCompile(`\bTODO\(\w+\)`)

// codeSubject matches the clause before "temporarily disabled" when what is
// disabled is code: a test, a check, or a declaration named first ("Batch
// is"). Without one it is a state the program tracks: "the account is
// temporarily disabled".
var codeSubject = regexp.MustCompile(`(?i)\b(?:this|the|these|we)\b.*\b(?:tests?|checks?|features?|code|steps?|validations?|functions?|handlers?|endpoints?|jobs?|routes?|rules?|assertions?)\b|\bwe\b|^\s*(?-i:[A-Z])\w* (?:is|are|was|has been)\s*$`)

// stateForNow matches a "for now" about a state something is in: "an
// atelet that is only missing for now". The words a code takes ("only
// supported for now") are in codeStates.
var stateForNow = regexp.MustCompile(`(?i)\b(?:is|are|was|were|be|been|stays?|remains?)(?: only| just| still)? (\w+) for now`)

// codeStates are the words of a "for now" that say what the code does.
var codeStates = map[string]bool{
	"disabled": true, "skipped": true, "stubbed": true, "hardcoded": true, "unused": true, "unsupported": true,
	"unimplemented": true, "ignored": true, "supported": true, "handled": true, "implemented": true, "needed": true,
	"required": true, "allowed": true, "enabled": true, "off": true, "on": true, "a": true, "an": true, "the": true,
}

// forNowCompany are the words that, in the clause of a "for now", make it
// about the code rather than about a state the program is in.
var forNowCompany = regexp.MustCompile(`(?i)\b(?:we|just|only|simplified|no-?op|no op|todo)\b`)

// ends matches a sentence after a "for now" that says what ends it: "Finer
// permissions come with user accounts and roles."
var ends = regexp.MustCompile(`(?i)\b(?:comes? with|(?:once|until) (?:we|the|a|an|it|that|this)\b|will be (?:replaced|removed) (?:by|with|when|once)|when .*\b(?:lands?|ships?|arrives?|is added|is ready))\b`)

// statesUnknown matches a guess that goes on to say what is not known, or
// what would settle it, as the check asks a guess to.
var statesUnknown = regexp.MustCompile(`(?i)\b(?:would be needed|would need|is (?:unknown|unclear|not known)|no way to (?:know|tell)|cannot (?:know|tell))\b`)

// doubtsChoice matches a doubt about what the code ought to do ("I'm not sure
// we should even warn"), not about what it does.
var doubtsChoice = regexp.MustCompile(`(?i)\bnot sure (?:if |whether |that )?(?:we|it|this|that|i|you|there|they)\b.*?\b(?:should|ought|want|worth|need|makes sense)\b`)

// mayCost matches a doubt that says what acting on it may cost: "not sure
// if this is necessary, and it may preclude some operational patterns".
var mayCost = regexp.MustCompile(`(?i)\b(?:because|since|(?:and|as) it (?:may|might|could|would))\b`)

// leavesOut matches a "simplified version" followed by what the full one
// does and this one does not.
var leavesOut = regexp.MustCompile(`(?i)simplified version\b[^.]*(?:—|–|--|\b(?:without|that (?:skips|ignores|omits|leaves)|which (?:skips|ignores|omits|leaves)|instead|only)\b)`)

// requirement matches the number of a requirement or a ticket: R17, ENG-204.
var requirement = regexp.MustCompile(`\b[A-Z]{1,6}-?\d+\b`)

// hedge reports each comment block of f holding a phrase of a hedge,
// temporary or uncertain check that is on, at the line the phrase starts
// on, once per block and check.
func hedge(pass *analysis.Pass, f *ast.File, s Settings) {
	test := strings.HasSuffix(pass.Fset.Position(f.Package).Filename, "_test.go")
	for _, cg := range f.Comments {
		lines := prose(f, cg)
		text, starts := joinProse(lines, false)
		match := unquoted(text)
		find := func(check string, re *regexp.Regexp, msg func(phrase string, at int) (string, bool)) {
			if !s.enabled(check) {
				return
			}
			for _, m := range re.FindAllStringSubmatchIndex(match, -1) {
				phrase := strings.TrimRight(text[m[2]:m[3]], " .,;:)!?'")
				if why, ok := msg(phrase, m[2]); ok {
					pass.Report(analysis.Diagnostic{Pos: lines[lineAt(starts, m[2])].pos, Category: check, Message: check + `: "` + phrase + `" ` + why})
					return
				}
			}
		}
		find(Hedge, hedgePhrases, func(p string, at int) (string, bool) { return hedgeFix(pass, f, cg, match, p, at) })
		find(Temporary, temporaryPhrases, func(p string, at int) (string, bool) {
			if !temporary(match, p, at) || ends.MatchString(sentenceAfter(match, at)) {
				return "", false
			}
			if later.MatchString(match) {
				return "keeps code for a need to come: if nothing exercises it today (a branch no case takes, a field no row sets), " +
					"delete it, and add it back with the code that needs it", true
			}
			if strings.Contains(match, "TODO") {
				return "marks the code temporary, and the TODO with it says what ends it but not who: write TODO(owner) or link the issue; " +
					"if this is how the code is meant to work, drop the TODO and say that plainly", true
			}
			return "marks the code temporary with nothing tracking what ends it: link the issue that removes it, or write " +
				"TODO(owner) naming what ends it; if this is how the code is meant to work, say that plainly", true
		})
		find(Uncertain, uncertainPhrases, func(p string, at int) (string, bool) {
			lower := strings.ToLower(p)
			if test && strings.Contains(lower, "should") || strings.HasPrefix(lower, "probably") && sizing.MatchString(sentenceAt(match, at)) ||
				statesUnknown.MatchString(sentenceAt(match, at)) || strings.HasPrefix(lower, "not sure") && mayCost.MatchString(sentenceAt(match, at)) {
				return "", false
			}
			if doubtsChoice.MatchString(sentenceAt(match, at)) {
				return "doubts a choice, which no test settles: say what the code does, why, and what would change it", true
			}
			return "guesses: test the claim, then state it plainly; if it cannot be known, say what is unknown and why", true
		})
	}
}

// hedgeFix is the fix a hedge's message names, and false where phrase, at
// offset at of text, is no hedge: a "for simplicity" justifying a design
// choice, as no corner it cuts is named; a shorter form of something that
// says what it leaves out; a "not yet" that names the requirement to come. A hedge
// about an unused parameter is fixed by dropping it; a stub that answers
// success, by making it fail. No fix asks for the missing feature.
func hedgeFix(pass *analysis.Pass, f *ast.File, cg *ast.CommentGroup, text, phrase string, at int) (string, bool) {
	sentence := sentenceAt(text, at)
	lower := strings.ToLower(phrase)
	switch {
	case unused.MatchString(sentence):
		return "excuses a parameter the code does not use: drop it from the signature and its callers; " +
			"if an interface or a callback type fixes the signature, say which instead", true
	case lower == "for simplicity" && !cornerCut.MatchString(sentence):
		return "", false
	case lower == "simplified version" && (wrapperDoc(f, cg) || leavesOut.MatchString(sentence)):
		return "", false
	case lower == "not yet implemented" && requirement.MatchString(sentence):
		return "", false
	case lower == "not yet implemented" && skipsBelow(pass, f, cg):
		return "", false
	case lower == "not yet implemented" && strings.Contains(text, "TODO") && floating(f, cg) && implemented(f):
		return "is a TODO the code below already answers: delete it, or name what is still missing", true
	case lower == "not yet implemented" || lower == "placeholder implementation":
		if name, ok := stubOf(pass, f, cg); ok {
			return "hedges, and " + name + " reports success: a stub must fail until it is written, so no caller takes it for done: " +
				"return an error, or 501 Not Implemented from an HTTP handler", true
		}
	}
	return "hedges: say as plain fact what the code does, what it leaves out and what a caller meets there; " +
		"the missing part is work of its own, not this fix", true
}

// wrapperDoc reports whether cg documents a function whose body is one
// call, returned or not: "a simplified version of DownloadFile" describes
// a wrapper that fills in DownloadFile's options, no corner cut.
func wrapperDoc(f *ast.File, cg *ast.CommentGroup) bool {
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Doc != cg || fn.Body == nil || len(fn.Body.List) != 1 {
			continue
		}
		switch s := fn.Body.List[0].(type) {
		case *ast.ReturnStmt:
			if len(s.Results) == 1 {
				_, call := s.Results[0].(*ast.CallExpr)
				return call
			}
		case *ast.ExprStmt:
			_, call := s.X.(*ast.CallExpr)
			return call
		}
	}
	return false
}

// skipsBelow reports whether a call within the three lines below cg, or
// anywhere below it in the test cg sits in, skips the test (t.Skip, or a
// helper named for skipping): the comment says why the test, or the case a
// table lists, is skipped, a fact about the product, not a hedge.
func skipsBelow(pass *analysis.Pass, f *ast.File, cg *ast.CommentGroup) bool {
	end := pass.Fset.Position(cg.End()).Line
	last := end + 3
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") && fn.Pos() < cg.Pos() && cg.End() < fn.End() {
			last = pass.Fset.Position(fn.End()).Line
		}
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		line := pass.Fset.Position(call.Pos()).Line
		if line <= end || line > last {
			return true
		}
		name := ""
		switch fun := ast.Unparen(call.Fun).(type) {
		case *ast.Ident:
			name = fun.Name
		case *ast.SelectorExpr:
			name = fun.Sel.Name
		}
		found = strings.Contains(strings.ToLower(name), "skip")
		return !found
	})
	return found
}

// floating reports whether cg is in no declaration: a note at the top of a
// file, about the file.
func floating(f *ast.File, cg *ast.CommentGroup) bool {
	for _, d := range f.Decls {
		if start := declStart(d); start <= cg.Pos() && cg.End() <= d.End() {
			return false
		}
	}
	return true
}

// implemented reports whether f declares a function with a body of two
// statements or more: code that answers a file-level "not yet
// implemented".
func implemented(f *ast.File) bool {
	return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
		fn, ok := d.(*ast.FuncDecl)
		return ok && fn.Body != nil && len(fn.Body.List) >= 2
	})
}

// stubOf returns the name of the function cg documents or sits in when
// that function can report a failure, by an error result or an
// http.ResponseWriter, and never does: no panic, no error but nil
// returned, no http.Error, no status of 400 or more.
func stubOf(pass *analysis.Pass, f *ast.File, cg *ast.CommentGroup) (string, bool) {
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Doc != cg && (cg.Pos() < fn.Body.Lbrace || cg.End() > fn.Body.Rbrace) {
			continue
		}
		return fn.Name.Name, canFail(pass, fn) && !fails(pass, fn.Body)
	}
	return "", false
}

// canFail reports whether fn returns an error or takes an
// http.ResponseWriter, so it can report a failure without a new signature.
func canFail(pass *analysis.Pass, fn *ast.FuncDecl) bool {
	sig, ok := pass.TypesInfo.Defs[fn.Name].Type().(*types.Signature)
	if !ok {
		return false
	}
	if r := sig.Results(); r.Len() > 0 && types.Identical(r.At(r.Len()-1).Type(), types.Universe.Lookup("error").Type()) {
		return true
	}
	for i := range sig.Params().Len() {
		if named, ok := sig.Params().At(i).Type().(*types.Named); ok && named.Obj().Pkg() != nil &&
			named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "ResponseWriter" {
			return true
		}
	}
	return false
}

// fails reports whether body reports a failure: it panics, returns an
// error that is not nil, calls http.Error, or names a status of 400 or
// more.
func fails(pass *analysis.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "panic" {
				found = true
			}
		case *ast.ReturnStmt:
			for _, r := range n.Results {
				if t := pass.TypesInfo.TypeOf(r); t != nil && types.Implements(t, errorType) && !isNil(r) {
					found = true
				}
			}
		case *ast.SelectorExpr:
			found = isHTTP(pass, n) && (n.Sel.Name == "Error" || failStatus(pass, n))
		case *ast.BasicLit:
			found = failStatus(pass, n)
		}
		return !found
	})
	return found
}

// failStatus reports whether e is an integer constant from 400 to 599, an
// HTTP status that reports a failure.
func failStatus(pass *analysis.Pass, e ast.Expr) bool {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return false
	}
	v, exact := constant.Int64Val(tv.Value)
	return exact && v >= 400 && v < 600
}

// errorType is the error interface.
var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// isHTTP reports whether sel is a selector on the net/http package.
func isHTTP(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	pkg, ok := pass.TypesInfo.Uses[id].(*types.PkgName)
	return ok && pkg.Imported().Path() == "net/http"
}

// temporary reports whether phrase, at offset at of text, marks the code
// temporary with nothing tracking it. A "for now" counts only when it opens
// a clause ("For now, ...") or shares one with we, just, only, simplified,
// no-op or TODO, and its sentence gives no reason or end: "another replica
// owns this for now" is the program's state, not the code's.
func temporary(text, phrase string, at int) bool {
	start, end := sentenceBounds(text, at)
	sentence := text[start:end]
	if tracked.MatchString(sentence) || ownedTODO.MatchString(text) {
		return false
	}
	lower := strings.ToLower(phrase)
	if strings.HasPrefix(lower, "temporarily") {
		before := sentence[strings.LastIndexAny(sentence[:at-start], clauseSeps)+1 : at-start]
		return strings.TrimSpace(before) == "" || codeSubject.MatchString(before)
	}
	if lower != "for now" {
		return true
	}
	if forNowSettled.MatchString(sentence) {
		return false
	}
	before := strings.TrimSpace(text[start:at])
	after := strings.TrimSpace(text[at+len(phrase) : end])
	opens := before == "" || strings.HasSuffix(before, ";") || strings.HasSuffix(before, ":") ||
		strings.HasSuffix(before, "(") || strings.HasSuffix(before, "—") || strings.HasSuffix(before, "–") ||
		strings.HasSuffix(before, ",") && after != "" && !strings.ContainsAny(after[:1], ".!?)")
	if opens {
		return true
	}
	clause := clauseAt(sentence, at-start)
	if m := stateForNow.FindStringSubmatch(clause); m != nil && !codeStates[strings.ToLower(m[1])] {
		return false
	}
	return forNowCompany.MatchString(clause)
}

// clauseSeps are the marks that end a clause.
const clauseSeps = ",;:()—–"

// clauseAt is the clause of sentence holding offset at: from the last
// comma, semicolon, colon, parenthesis or dash before it to the next.
func clauseAt(sentence string, at int) string {
	start := strings.LastIndexAny(sentence[:at], clauseSeps) + 1
	end := len(sentence)
	if i := strings.IndexAny(sentence[at:], clauseSeps); i >= 0 {
		end = at + i
	}
	return sentence[start:end]
}
