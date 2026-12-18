// Package vocab defines an Analyzer that reports identifiers using a banned
// word, and with -scope string literals and comments too.
//
// A rename only finishes if something counts what is left. Configure the
// words a codebase has retired, or never wants, with -words, and vocab
// reports every identifier that still uses one, declarations and uses alike.
// With no words configured it reports nothing.
//
// Matching is by whole camelCase or snake_case word, case-insensitively, so
// the banned word "age" matches userAge and AGE_LIMIT but not image, manager
// or pageSize. A word with several parts, written "legacy client" or
// "LegacyClient", matches those words in sequence. Each word is either
// banned, written "word" (or "word="), and reported as a banned word with no
// suggestion; or retired, written "old=new", and reported as a retired word
// with "use new". Generated files are skipped; test files are not, since a
// rename is not done while its tests still use the old name.
//
// -scope says what is read: idents (the default), literals (the contents
// of string literals, struct tags included, but not import paths) and
// comments (the text of every comment, doc comments included, but not
// directives such as //go:build or //gosloplint:ignore). In text, each run
// of letters, digits and underscores is split into words the same way, so
// "tenant_id" in a literal has the word tenant. Each literal and comment is
// reported once, for the first banned word in it.
package vocab

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/camel"
	"github.com/chrisrob11/gosloplint/internal/listflag"
)

// The scopes -scope accepts.
const (
	ScopeIdents   = "idents"
	ScopeLiterals = "literals"
	ScopeComments = "comments"
)

// Scopes lists every scope.
var Scopes = []string{ScopeIdents, ScopeLiterals, ScopeComments}

// Analyzer reports identifiers that use a word set by -words; New builds one
// with explicit settings instead.
var Analyzer = newAnalyzer(&wordList{}, &[]string{ScopeIdents}, true)

// Settings configures an Analyzer built by New.
type Settings struct {
	// Words are the banned words. A word may have parts ("legacy client" or
	// LegacyClient), and a replacement after = ("TableID=RelationID"). With
	// none, the Analyzer reports nothing.
	Words []string
	// Scope is what is read: idents, literals, comments. Empty means
	// idents.
	Scope []string
}

// Validate reports an unknown scope.
func (s Settings) Validate() error { return validScope(s.Scope) }

func validScope(scope []string) error {
	for i, sc := range scope {
		if !slices.Contains(Scopes, sc) {
			return fmt.Errorf("scope[%d]: unknown scope %q (known: %s)", i, sc, strings.Join(Scopes, ", "))
		}
	}
	return nil
}

// New returns a vocab Analyzer configured by s rather than by flags. It
// panics if s does not pass Validate.
func New(s Settings) *analysis.Analyzer {
	if err := s.Validate(); err != nil {
		panic("vocab.New: " + err.Error())
	}
	list := wordList{}
	for _, w := range s.Words {
		list.add(w)
	}
	scope := []string{ScopeIdents}
	if len(s.Scope) > 0 {
		scope = s.Scope
	}
	return newAnalyzer(&list, &scope, false)
}

func newAnalyzer(words *wordList, scope *[]string, withFlag bool) *analysis.Analyzer {
	a := &analysis.Analyzer{
		Name: "vocab",
		Doc:  "vocab: report identifiers that use a banned word\n\nReports every identifier containing one of the words set by -words, matched by whole camelCase or snake_case word; with -scope, string literals and comments too. A word written old=new names its replacement. With no words configured it reports nothing.",
		URL:  "https://github.com/chrisrob11/gosloplint#vocab",
	}
	a.Run = func(pass *analysis.Pass) (any, error) {
		if err := validScope(*scope); err != nil {
			return nil, err
		}
		run(pass, words.banned(), *scope)
		return nil, nil
	}
	if withFlag {
		a.Flags.Var(words, "words",
			`comma-separated banned words; a word may have parts ("legacy client" or LegacyClient) and a replacement (old=new)`)
		a.Flags.Var(listflag.List{Items: scope}, "scope",
			"comma-separated scopes read: idents, literals, comments")
	}
	return a
}

// wordList is a comma-separated flag value.
type wordList []string

func (w *wordList) String() string { return strings.Join(*w, ",") }

func (w *wordList) Set(v string) error {
	*w = nil
	for _, word := range strings.Split(v, ",") {
		w.add(word)
	}
	return nil
}

func (w *wordList) add(word string) {
	if word = strings.TrimSpace(word); word != "" {
		*w = append(*w, word)
	}
}

// ban is one banned word and its replacement, "" for none.
type ban struct{ word, use string }

// describe names the word as a finding does: a banned word, or a retired
// one and what replaces it.
func (b ban) describe() string {
	if b.use == "" {
		return fmt.Sprintf("the banned word %q: write it without that word", b.word)
	}
	return fmt.Sprintf("the retired word %q: use %s", b.word, b.use)
}

func (w wordList) banned() []ban {
	out := make([]ban, 0, len(w))
	for _, entry := range w {
		word, use, _ := strings.Cut(entry, "=")
		if word = strings.TrimSpace(word); word != "" {
			out = append(out, ban{word: word, use: strings.TrimSpace(use)})
		}
	}
	return out
}

func run(pass *analysis.Pass, bans []ban, scope []string) {
	if len(bans) == 0 {
		return
	}
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		if slices.Contains(scope, ScopeIdents) {
			idents(pass, file, bans)
		}
		if slices.Contains(scope, ScopeLiterals) {
			literals(pass, file, bans)
		}
		if slices.Contains(scope, ScopeComments) {
			comments(pass, file, bans)
		}
	}
}

func idents(pass *analysis.Pass, file *ast.File, bans []ban) {
	ast.Inspect(file, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || id.Name == "_" {
			return true
		}
		for _, b := range bans {
			if !camel.HasWord(id.Name, b.word) {
				continue
			}
			verb := "uses"
			if pass.TypesInfo.Defs[id] != nil {
				verb = "declares"
			}
			pass.Reportf(id.Pos(), "%s %s, which contains %s", verb, id.Name, b.describe())
			break
		}
		return true
	})
}

func literals(pass *analysis.Pass, file *ast.File, bans []ban) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ImportSpec:
			return false // an import path names a package, not text
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(x.Value)
			if err != nil {
				return true
			}
			if b, ok := firstBan(text, bans); ok {
				pass.Reportf(x.Pos(), "string literal contains %s", b.describe())
			}
		}
		return true
	})
}

func comments(pass *analysis.Pass, file *ast.File, bans []ban) {
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			if isDirective(c.Text) {
				continue
			}
			if b, ok := firstBan(c.Text, bans); ok {
				pass.Reportf(c.Pos(), "comment contains %s", b.describe())
			}
		}
	}
}

// isDirective reports whether a comment is a directive: //word:rest with no
// space after the slashes, as //go:build and //gosloplint:ignore are.
func isDirective(text string) bool {
	rest, ok := strings.CutPrefix(text, "//")
	if !ok {
		return false
	}
	name, _, found := strings.Cut(rest, ":")
	return found && name != "" && strings.IndexFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) < 0
}

func firstBan(text string, bans []ban) (ban, bool) {
	words := camel.TextWords(text)
	for _, b := range bans {
		if camel.HasWordIn(words, b.word) {
			return b, true
		}
	}
	return ban{}, false
}
