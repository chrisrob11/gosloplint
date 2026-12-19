package guide

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/chrisrob11/gosloplint"
)

// TestEveryCheckHasItsOwnSection: each check of an analyzer, and of
// layout, has a section its URL and `explain` point at, so a doc that
// loses a check's heading fails here. exp is experimental and documents
// some checks only together.
func TestEveryCheckHasItsOwnSection(t *testing.T) {
	ts, err := topics()
	if err != nil {
		t.Fatal(err)
	}
	for name, checks := range gosloplint.Checks() {
		if name == "exp" {
			continue
		}
		topic := ts[name]
		if topic == nil {
			t.Errorf("no topic for %s", name)
			continue
		}
		for _, c := range checks {
			if _, ok := topic.elsewhere[c]; !ok && topic.doc.check(c) == nil {
				t.Errorf("%s:%s has no section of its own", name, c)
			}
		}
	}
}

// TestEveryCheckHasItsOwnSummary: `explain <analyzer>:<check>` opens with a
// line saying what that check reports, so no two checks of an analyzer may
// share one, nor fall back to the analyzer's. exp documents some checks
// only together.
func TestEveryCheckHasItsOwnSummary(t *testing.T) {
	ts, err := topics()
	if err != nil {
		t.Fatal(err)
	}
	for name, checks := range gosloplint.Checks() {
		if name == "exp" || len(checks) < 2 {
			continue
		}
		seen := map[string]string{}
		for _, c := range checks {
			s := ts[name].summary(c)
			if s == ts[name].Summary {
				t.Errorf("%s:%s has no summary of its own: add `- `%s`: what it reports.` to its doc's list of checks", name, c, c)
				continue
			}
			if other, dup := seen[s]; dup {
				t.Errorf("%s:%s and %s:%s share the summary %q", name, other, name, c, s)
			}
			seen[s] = c
		}
	}
}

// TestSummary reads a check's summary from its heading, else from the
// doc's list or table of checks, the check opening a bullet, nested under
// what is reported, or closing one.
func TestSummary(t *testing.T) {
	d := parse("x.md", "# T\n\n- `a-b`: a thing (with detail). More.\n- `c`, off by default: the c case;\n  continued\n"+
		"- a call to F:\n  - `in-init` in `init`;\n- a value outside a setter: `outside`;\n\n| `row` | a row case | on |\n| `x:qual` | a qualified row | on |\n\n"+
		"## How to fix\n\n### `h`: the h case\n\n```\n- `fenced`: no\n```\n")
	for check, want := range map[string]string{
		"a-b": "a thing", "c": "the c case", "in-init": "a call to F in init", "outside": "a value outside a setter",
		"row": "a row case", "qual": "a qualified row", "h": "the h case", "fenced": "", "none": "",
	} {
		if got := d.summary(check); got != want {
			t.Errorf("summary(%s) = %q, want %q", check, got, want)
		}
	}
}

// TestEveryAnalyzerHasGuidance: each analyzer's doc says how to fix its
// findings and when an ignore is right, the two sections explain prints.
func TestEveryAnalyzerHasGuidance(t *testing.T) {
	ts, err := topics()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range gosloplint.Analyzers() {
		for _, heading := range []string{fixHeading, ignoreHeading} {
			if ts[a.Name].doc.section(heading) == nil {
				t.Errorf("docs/analyzers/%s.md has no %q section", a.Name, heading)
			}
		}
	}
}

func TestURL(t *testing.T) {
	for _, tc := range []struct{ analyzer, check, want string }{
		{"ctxthread", "struct-field", "docs/analyzers/ctxthread.md#struct-field"},
		{"ctxthread", "withvalue-outside-setter", "docs/analyzers/ctxthread.md#value-outside-accessor-and-withvalue-outside-setter"},
		{"ctxthread", "", "docs/analyzers/ctxthread.md#how-to-fix"},
		{"errtext", "dup", "docs/analyzers/errtext.md#dup-one-sentinel-message-in-two-packages"},
		{"dupl", "cross", "docs/dupl-command.md"},
		{"decodeindex", "", "docs/analyzers/decodeindex.md#how-to-fix"},
		{"exp", "", "docs/exp-command.md"},
		{"layout", "tinymodule", "docs/layout-command.md#tinymodule-a-module-with-no-reason-to-be-versioned-apart"},
		{"emptyid", Ignore, "docs/ignore.md"},
	} {
		if got := URL(tc.analyzer, tc.check); got != Base+tc.want {
			t.Errorf("URL(%q, %q) = %q, want %q", tc.analyzer, tc.check, got, Base+tc.want)
		}
	}
	if got := URL("nosuch", ""); got != "" {
		t.Errorf("URL of an unknown analyzer = %q, want none", got)
	}
}

func TestExplainAnAnalyzer(t *testing.T) {
	var b strings.Builder
	if err := Explain(&b, "testsleep"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"testsleep: report time.Sleep in a test file\n" + Base + "docs/analyzers/testsleep.md#how-to-fix\n\n## How to fix\n",
		"### `fake-latency`",
		"\nChecks: fake-latency, poll, timestamp, wait, window. Run gosloplint explain testsleep:<check> for one.\n",
		"\n## When an ignore is right\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("explain testsleep lacks %q:\n%s", want, out)
		}
	}
}

func TestExplainACheck(t *testing.T) {
	var b strings.Builder
	if err := Explain(&b, "ctxthread:struct-field"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.HasPrefix(out, "ctxthread:struct-field: report a struct field of type context.Context") || !strings.Contains(out, "\n### `struct-field`\n") ||
		!strings.Contains(out, "\n## When an ignore is right\n") {
		t.Errorf("explain ctxthread:struct-field lacks its section or the ignore section:\n%s", out)
	}
	if strings.Contains(out, "### `background`") || strings.Contains(out, "Checks:") {
		t.Errorf("explain ctxthread:struct-field prints another check's section or the checks:\n%s", out)
	}
}

// TestExplainElsewhere: dupl:cross is documented with gosloplint dupl, an
// ignore finding with the directive, and a command with no How to fix
// section prints its whole doc.
func TestExplainElsewhere(t *testing.T) {
	for target, want := range map[string]string{
		"dupl:cross":     "dupl:cross: Copies across packages: `gosloplint dupl`\n" + Base + "docs/dupl-command.md\n\nEvery analyzer",
		"emptyid:ignore": "emptyid:ignore: Suppressing one finding: `//gosloplint:ignore`\n" + Base + "docs/ignore.md\n",
		"exp":            "exp: Experimental checks: `gosloplint exp`\n" + Base + "docs/exp-command.md\n\n`gosloplint exp`",
	} {
		var b strings.Builder
		if err := Explain(&b, target); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(b.String(), want) {
			t.Errorf("explain %s =\n%s\nwant it to start %q", target, b.String(), want)
		}
	}
}

func TestExplainUnknown(t *testing.T) {
	for target, want := range map[string]string{
		"ctxthred":              "ctxthread",
		"steer:returns-anu":     "steer:returns-any",
		"testsleep:fake-latenc": "testsleep:fake-latency",
	} {
		var unknown *UnknownError
		if err := Explain(&strings.Builder{}, target); !errors.As(err, &unknown) || unknown.Nearest[0] != want {
			t.Errorf("explain %s: %v, want an UnknownError naming %s first", target, err, want)
		}
	}
}

func TestList(t *testing.T) {
	var b strings.Builder
	if err := List(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nctxthread    report a context created from nothing",
		"\n             checks: fail-open, no-op\n",
		"\nlayout       Packages and modules that should not stand alone",
		"\nRun gosloplint explain <name>[:<check>]",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("list lacks %q:\n%s", want, b.String())
		}
	}
}

// TestParse: anchors are GitHub's, repeats numbered; a heading inside
// fenced code is none; a section ends at the next heading as deep or
// shallower.
func TestParse(t *testing.T) {
	d := parse("x.md", "# Title\n\nIntro.\n\n## How to fix\n\n### `a-b`: the A_b case\n\nfix a\n\n```sh\n# not a heading\n```\n\n### `a-b`\n\nagain\n\n## Next\n")
	if got := len(d.heads); got != 5 {
		t.Fatalf("%d headings, want 5", got)
	}
	if h := d.heads[2]; h.anchor != "a-b-the-a_b-case" || h.parent != fixHeading || d.text(h) != "### `a-b`: the A_b case\n\nfix a\n\n```sh\n# not a heading\n```\n" {
		t.Errorf("first a-b: anchor %q, parent %q, text %q", h.anchor, h.parent, d.text(h))
	}
	if h := d.heads[3]; h.anchor != "a-b" || d.check("a-b") != d.heads[2] {
		t.Errorf("second a-b: anchor %q; check a-b is not the first", h.anchor)
	}
	if d := parse("y.md", "## X\n\n## X\n"); d.heads[1].anchor != "x-1" {
		t.Errorf("a repeated heading's anchor = %q, want x-1", d.heads[1].anchor)
	}
	if got := names("dup: one sentinel"); len(got) != 1 || got[0] != "dup" {
		t.Errorf("names(dup: ...) = %q", got)
	}
	if got := names("Two words: no"); got != nil {
		t.Errorf("names(Two words: no) = %q, want none", got)
	}
}

func TestBuildNeedsEveryDoc(t *testing.T) {
	if _, err := build(fstest.MapFS{}, gosloplint.Analyzers(), gosloplint.Checks()); err == nil {
		t.Error("build with no docs succeeded")
	}
	fsys := fstest.MapFS{}
	for _, p := range []string{"docs/layout-command.md", "docs/exp-command.md", "docs/ignore.md", "docs/analyzers/dupl.md"} {
		fsys[p] = &fstest.MapFile{Data: []byte("# T\n")}
	}
	if _, err := build(fsys, nil, nil); err != nil {
		t.Errorf("build with no analyzers: %v", err)
	}
	if _, err := build(fsys, gosloplint.Analyzers()[4:5], nil); err == nil {
		t.Error("build with dupl but not dupl-command.md succeeded")
	}
}
