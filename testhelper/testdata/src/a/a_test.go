package a

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"testing"

	"a/sub"
	"github.com/lib/conf"
	"other"
)

// Reported: each wraps code of this module and fails the test on its error,
// so no test that uses the helper can assert that error.

func mustParse(t *testing.T, s string) *Doc { // want `mustParse fails the test on the error of Parse, and no test in this package asserts Parse's error cases: add a test of Parse's error cases \(call it with bad input and check the error with require.Error or errors.Is\); the helper can stay for setup`
	t.Helper()
	d, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustKey(b *testing.B, s *Store) string { // want `mustKey fails the test on the error of Get`
	v, err := s.Get("k")
	if err != nil {
		b.Fatalf("get: %v", err)
	}
	return v
}

func MustVal(tb testing.TB) int { // want `MustVal fails the test on the error of Parse`
	d, err := Parse("x")
	if err != nil {
		tb.FailNow()
	}
	return len(d.Body)
}

// Not reported: sub is a sibling package of the module, tested where it
// lives, so here the helper only builds a fixture.
func mustSub(t *testing.T) int {
	n, err := sub.Open("x")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func mustMk(t *testing.T) *Doc { // want `mustMk fails the test on the error of Parse`
	var d *Doc
	func() {
		var err error
		if d, err = Parse("x"); err != nil {
			t.Fatal(err)
		}
	}()
	return d
}

type h struct{}

func (h) mustY(t *testing.T) *Doc { // want `mustY fails the test on the error of Parse`
	d, err := Parse("y")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustRng(n int, t *testing.T) (int, *Doc) { // want `mustRng fails the test on the error of Parse`
	d, err := Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return n, d
}

// Reported: a stdlib error beside it does not excuse the module's.
func mustMixed(t *testing.T, path string) *Doc { // want `mustMixed fails the test on the error of Parse`
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Reported: an alias of testing.T is still testing.T.
type tAlias = testing.T

func mustAlias(t *tAlias) *Doc { // want `mustAlias fails the test on the error of Parse`
	d, err := Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Not reported: fixture builders over the standard library. The test has no
// error case of json.Marshal, url.Parse or os.ReadFile to assert.
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParseURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Not reported: the error comes from another module.
func mustConf(t *testing.T) int {
	n, err := conf.Load("x")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Not reported: this module's code is called, but none of it can fail.
func mustCount(t *testing.T, s string) int {
	n := Count(s)
	if n == 0 {
		t.Fatal("empty")
	}
	return n
}

// Not reported: a lookup that fails the test when the row is missing hides
// no error.
func mustFind(t *testing.T, rows []string, want string) int {
	for i, r := range rows {
		if r == want {
			return i
		}
	}
	t.Fatalf("no row %q", want)
	return -1
}

// Not reported: the error comes from a helper in a test file, not from code
// under test.
func loadGolden(name string) (string, error) { return name, nil }

func mustGolden(t *testing.T) string {
	s, err := loadGolden("g")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Not reported: a call through a func value names no function.
func mustCall(t *testing.T, f func() (int, error)) int {
	n, err := f()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Not reported: an assertion helper with no result.
func mustAssert(t *testing.T) {
	t.Helper()
	if _, err := Parse("x"); err != nil {
		t.Fatal(err)
	}
}

// Not reported: the error is returned to the caller.
func mustBuild(t *testing.T) (*Doc, error) {
	t.Fatal("x")
	return Parse("x")
}

// Not reported: a setup fixture without the must prefix.
func openDB(t *testing.T) *Doc {
	d, err := Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Not reported: "must" inside the name is not the prefix.
func commust(t *testing.T) *Doc {
	d, err := Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Not reported: no fatal call.
func mustGet(t *testing.T) *Doc {
	t.Helper()
	d, err := Parse("x")
	if err != nil {
		t.Log(err)
	}
	return d
}

// Not reported: no testing parameter.
type fataler interface{ Fatal(...any) }

func mustGetFrom(s fataler) *Doc {
	d, err := Parse("x")
	if err != nil {
		s.Fatal(err)
	}
	return d
}

// Not reported: the testing value is not a parameter, so the helper is not
// handed a test to fail.
var sharedT *testing.T

func mustShared() *Doc {
	d, err := Parse("x")
	if err != nil {
		sharedT.Fatal(err)
	}
	return d
}

// Not reported: a T from another package.
func mustOther(t *other.T) *Doc {
	d, err := Parse("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Not reported: Fatal on a value that is not from package testing.
func mustLogged(t *testing.T, s fataler) *Doc {
	t.Helper()
	d, err := Parse("x")
	if err != nil {
		s.Fatal(err)
	}
	return d
}

// Not reported: a setup helper over a function whose error cases a test
// asserts directly is the idiomatic way to keep the other tests short.
func mustSpec(t *testing.T) *Doc {
	t.Helper()
	d, err := Spec("two gpus")
	if err != nil {
		t.Fatalf("Spec() failed: %v", err)
	}
	return d
}

func TestSpecRejectsBadJSON(t *testing.T) {
	if _, err := Spec("not json"); err == nil {
		t.Fatal("Spec() = nil error, want one")
	}
}

func mustDecode(t *testing.T) *Doc {
	d, err := Decode("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr bool
	}{{"", true}, {"x", false}} {
		_, err := Decode(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("Decode(%q) = %v", tc.in, err)
		}
	}
}

func mustLoad(t *testing.T) *Doc {
	d, err := Load("x")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoadEmpty(t *testing.T) {
	_, err := Load("")
	if !errors.Is(err, ErrEmpty) {
		t.Fatalf("Load(\"\") = %v, want ErrEmpty", err)
	}
}

// Not reported: a type assertion on the error checks which error a test
// got, as errors.As does.
func mustSchema(t *testing.T, doc string) *Doc {
	t.Helper()
	s, err := ParseSchema(doc)
	if err != nil {
		t.Fatalf("ParseSchema: %v", err)
	}
	return s
}

func TestParseSchemaUnsupported(t *testing.T) {
	_, err := ParseSchema("{}")
	ue, ok := err.(*UnsupportedError)
	if !ok {
		t.Fatalf("expected *UnsupportedError, got %T", err)
	}
	_ = ue
}

// Not reported: the helper's doc says the error is an invariant no test
// can reach.

// mustCyclePaths runs CyclePaths and fails the test on its error, which
// only a broken internal invariant can produce.
func mustCyclePaths(t *testing.T, s string) []string {
	t.Helper()
	paths, err := CyclePaths(s)
	if err != nil {
		t.Fatalf("CyclePaths: %v", err)
	}
	return paths
}

// Reported, with the way out for an error no test can reach.
func mustGrant(t *testing.T) *Doc { // want `mustGrant fails the test on the error of NewGrant, and no test in this package asserts NewGrant's error cases: add a test of NewGrant's error cases \(call it with bad input and check the error with require.Error or errors.Is\); the helper can stay for setup. If no input a test can build makes NewGrant fail, say in the helper's doc that the error is an unreachable invariant, or return \(T, error\) from the helper so each caller checks it`
	t.Helper()
	g, err := NewGrant()
	if err != nil {
		t.Fatalf("NewGrant: %v", err)
	}
	return g
}

// Not reported: entry points never start with must.
func TestA(t *testing.T) {
	if _, err := Parse("x"); err != nil {
		t.Fatal(err)
	}
}

var _ = []any{mustParse, mustKey, MustVal, mustMk, h.mustY, mustRng, mustMixed, mustAlias,
	mustJSON, mustParseURL, mustRead, mustConf, mustCount, mustFind, mustGolden, mustCall,
	mustAssert, mustBuild, openDB, commust, mustGet, mustGetFrom, mustOther, mustLogged, mustShared, mustSub,
	mustSpec, mustDecode, mustLoad, mustSchema, mustCyclePaths, mustGrant}

// Not reported: a test compares Seal's error with the one it expects, as
// multica's secretbox test does.
func mustSeal(t *testing.T) *Doc {
	d, err := Seal("k")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSealRejectsABadKey(t *testing.T) {
	if _, err := Seal(""); err != ErrBadKey {
		t.Fatalf("err = %v", err)
	}
}
