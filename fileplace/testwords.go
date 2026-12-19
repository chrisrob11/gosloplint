package fileplace

import (
	"go/ast"
	"slices"
	"strings"
)

// namedByWords reports whether the words of test file f's name say what its
// tests check, in any order, its kind (_bench, _fuzz) aside: all of them are
// in the tests' names, or all but one of three or more; one is in the name
// of each of several tests (claimer_contract_test.go holding TestClaimer...);
// or the first is a prefix its siblings share (schema_*_test.go) and half of
// the rest are in the names.
func (p *pkg) namedByWords(f *file) bool {
	stem := f.stem
	for _, suf := range testSuffixes {
		stem = strings.TrimSuffix(stem, suf)
	}
	words := strings.Split(stem, "_")
	tests := f.testNames()
	in := func(w string) int {
		n := 0
		for _, t := range tests {
			if testHolds(t, w) {
				n++
			}
		}
		return n
	}
	found := 0
	for _, w := range words {
		n := in(w)
		if n > 1 && n == len(tests) {
			return true
		}
		if n > 0 {
			found++
		}
	}
	if found == len(words) || len(words) > 2 && found == len(words)-1 {
		return true
	}
	if len(words) < 2 || p.testsPrefixed(words[0]) < minGroup {
		return false
	}
	rest := 0
	for _, w := range words[1:] {
		if in(w) > 0 {
			rest++
		}
	}
	return 2*rest >= len(words)-1
}

// testHolds reports whether a test's name holds w, a part of a file's name,
// as a run of its words, or as another form of one: acceptance of Accept,
// propagation of Propagates.
func testHolds(test, w string) bool {
	if covers(norm(w), test, false) {
		return true
	}
	return slices.ContainsFunc(lowerWords(test), func(x string) bool {
		n := 0
		for n < min(len(x), len(w)) && x[n] == w[n] {
			n++
		}
		return n >= 5 && len(x)-n <= 3 && len(w)-n <= 4
	})
}

// testsPrefixed is how many test files of the directory are named stem, "_"
// and something more.
func (p *pkg) testsPrefixed(stem string) int {
	n := 0
	for _, s := range p.testFiles {
		if strings.HasPrefix(s, stem+"_") {
			n++
		}
	}
	return n
}

// testNames are the names of the tests a test file declares.
func (f *file) testNames() []string {
	var out []string
	for _, d := range f.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil {
			continue
		}
		for _, p := range testPrefixes {
			if name, ok := strings.CutPrefix(fd.Name.Name, p); ok {
				out = append(out, name)
			}
		}
	}
	return out
}

// testPrefixes start the names of the functions go test runs.
var testPrefixes = []string{"Test", "Benchmark", "Fuzz", "Example"}

// hasTests reports whether a test file declares a Test, Benchmark, Fuzz or
// Example function: without one it holds fixtures and helpers that the
// package's tests share.
func (f *file) hasTests() bool { return len(f.testNames()) > 0 }
