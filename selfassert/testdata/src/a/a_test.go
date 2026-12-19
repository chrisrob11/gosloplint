package a

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	other "mylib/assert"
)

// Reported: the two compared arguments are one expression written twice.
func TestSelfCompareArgs(t *testing.T) {
	got := Config{Name: "x"}
	assert.Equal(t, got.Name, got.Name) // want `assert.Equal compares got.Name to itself, so it passes whatever got.Name holds: compare against the expected value, written out independently of the code under test`
}

// Reported: a call into the standard library is the same value twice.
func TestSelfCompareStdlibCall(t *testing.T) {
	require.Equal(t, strings.ToLower("X"), strings.ToLower("X")) // want `require.Equal compares strings.ToLower\("X"\) to itself`
}

// Reported: every equality assertion, not only Equal.
func TestSelfCompareVariants(t *testing.T) {
	x := Join("a", "b")
	assert.Equalf(t, x, x, "msg")   // want `assert.Equalf compares x to itself`
	assert.EqualValues(t, x, x)     // want `assert.EqualValues compares x to itself`
	assert.Same(t, &x, &x)          // want `assert.Same compares &x to itself`
	assert.Exactly(t, x, x)         // want `assert.Exactly compares x to itself`
	require.Samef(t, &x, &x, "msg") // want `require.Samef compares &x to itself`
}

// Reported: the method form on *Assertions, where the compared values are the
// first two arguments.
func TestSelfCompareMethodForm(t *testing.T) {
	got := Config{Name: "x"}
	is := assert.New(t)
	must := require.New(t)
	is.Equal(got.Name, got.Name)   // want `assert.Equal compares got.Name to itself`
	must.Equal(got.Name, got.Name) // want `require.Equal compares got.Name to itself`
}

// Reported: the same in an if, with == and with !=. The third is a
// placeholder check over the standard library's os.FileInfo.
func TestSelfCompareBinary(t *testing.T) {
	for _, kw := range []string{"a"} {
		if kw != kw { // want `!= compares kw to itself, so it is false whatever kw holds`
			t.Errorf("keyword %q is not lowercase", kw)
		}
	}
	if "" == "" { // want `== compares "" to itself, so it is true whatever "" holds: neither side comes from the code under test, so there is no expected value to fix: call the code whose check this copies with that value and assert what it does, or delete the comparison$`
		return
	}
	info, _ := os.Stat(".")
	if info.Mode() != info.Mode() { // want `!= compares info.Mode\(\) to itself`
		t.Log("placeholder")
	}
}

// Reported: two names, one initialiser, compared through an index expression
// rather than directly.
func TestAliasedInitViaIndex(t *testing.T) {
	cfg := Config{Fields: map[string]string{"cq": "x"}}
	plain := cfg.Fields
	empty := cfg.Fields
	for name := range plain {
		assert.Equal(t, plain[name], empty[name]) // want `assert.Equal compares plain and empty, which hold the same initialiser cfg.Fields, so it passes whatever that evaluates to: compare against the expected value`
	}
}

// Reported: the aliased shape compared with == and != and declared with var.
func TestAliasedInitBinary(t *testing.T) {
	cfg := Config{Name: "x"}
	var a = cfg.Name
	var b = cfg.Name
	if a == b { // want `== compares a and b, which hold the same initialiser cfg.Name`
		return
	}
	t.Error("unreachable")
}

func TestAliasedInitNotEqual(t *testing.T) {
	cfg := Config{Name: "x"}
	a := cfg.Name
	b := cfg.Name
	if a != b { // want `!= compares a and b, which hold the same initialiser cfg.Name`
		t.Error("unreachable")
	}
}

// Reported: an initialiser calling into the standard library.
func TestAliasedInitStdlib(t *testing.T) {
	want := strings.ToLower("X")
	got := strings.ToLower("X")
	require.Equal(t, want, got) // want `require.Equal compares want and got, which hold the same initialiser strings.ToLower\("X"\)`
}

// Not reported: a determinism check. Two calls of this module's code over
// the same input may differ, and the test asserts they do not.
func TestDeterministic(t *testing.T) {
	assert.Equal(t, Join("x", "y"), Join("x", "y"))
	if Join("x", "y") != Join("x", "y") {
		t.Error("Join is not deterministic")
	}
	cfg := Config{Name: "x"}
	if cfg.Hash() != cfg.Hash() {
		t.Error("Hash is not deterministic")
	}
	h := func(s string) string { return Join(s, s) }
	if h("a") != h("a") {
		t.Error("not deterministic through a closure")
	}
}

// Not reported: a singleton check.
func TestSingleton(t *testing.T) {
	if Shared() != Shared() {
		t.Error("Shared must return the same instance")
	}
}

// Not reported: two receives are two values.
func TestTwoReceives(t *testing.T) {
	addrs := make(chan string, 2)
	addrs <- "a"
	addrs <- "a"
	assert.Equal(t, <-addrs, <-addrs)
}

// Not reported: a uniqueness check over two locals with one initialiser.
func TestFreshNonce(t *testing.T) {
	first := newID()
	second := newID()
	if first == second {
		t.Fatal("separate events reuse their nonce")
	}
}

// Not reported: a determinism check over two locals with one initialiser.
func TestAliasedDeterminism(t *testing.T) {
	plain := familyOf("root", Join("x", "y"))
	again := familyOf("root", Join("x", "y"))
	for name := range plain {
		assert.Equal(t, plain[name], again[name])
	}
}

// Not reported: the compared sides call this module's code on the aliases.
func TestAliasedThroughACall(t *testing.T) {
	cfg := Config{Name: "x"}
	a := cfg
	b := cfg
	if a.Hash() != b.Hash() {
		t.Error("Hash is not deterministic")
	}
}

// Not reported: a round trip. The sides differ, and that is the assertion.
func TestRoundTrip(t *testing.T) {
	for _, in := range []string{"a", "bb", "ccc"} {
		assert.Equal(t, in, decode(encode(in)))
	}
}

// Not reported: two different prefixes compared to each other.
func TestRecordPrefix(t *testing.T) {
	all := recordPrefix("")
	one := recordPrefix("rec_1")
	assert.NotEqual(t, all, one)
	assert.True(t, len(all) < len(one))
}

// Not reported: two cases sharing an expected value are not a tautology.
func TestTableSharedWant(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a", "x"},
		{"b", "x"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, normalize(tc.in))
	}
}

// Not reported: two empty containers filled by different routes.
func TestTwoBuilders(t *testing.T) {
	viaA := make(map[string]int, 2)
	viaB := make(map[string]int, 2)
	fillA(viaA)
	fillB(viaB)
	assert.Equal(t, viaA, viaB)
}

// Not reported: two named constants that independently agree.
const wireVersion = 3
const protocolV3 = 3

func TestConstantsAgree(t *testing.T) {
	assert.Equal(t, wireVersion, protocolV3)
}

// Not reported: non-determinism asserted on purpose, with the negated
// assertion, with !=, and with two identical calls.
func TestGeneratesDistinctIDs(t *testing.T) {
	a := newID()
	b := newID()
	assert.NotEqual(t, a, b)
	assert.NotEqual(t, newID(), newID())
	assert.New(t).NotEqual(newID(), newID())
	if a != b {
		return
	}
	t.Error("same id twice")
}

// Not reported: a name reassigned after its initialiser holds something else
// by the comparison.
func TestReassigned(t *testing.T) {
	cfg := Config{Name: "x"}
	a := cfg.Name
	b := cfg.Name
	b = a + "x"
	assert.Equal(t, a, b)
}

// Not reported: a local whose address escapes may be written through it.
func TestAddressTaken(t *testing.T) {
	cfg := Config{Name: "x"}
	a := cfg.Name
	b := cfg.Name
	fill(&b)
	assert.Equal(t, a, b)
}

// Not reported: what the initialiser reads is assigned between the two
// definitions, so they hold different values.
func TestInitialiserInputChanges(t *testing.T) {
	name := "x"
	before := name
	name = "y"
	after := name
	assert.Equal(t, before, after)
}

// Not reported: x != x on a float is the NaN test.
func TestNaN(t *testing.T) {
	f := math.NaN()
	if f == f {
		t.Error("NaN equals itself")
	}
}

// Not reported: an Equal from a package that is not testify.
func TestOtherAssert(t *testing.T) {
	x := newID()
	_ = other.Equal(t, x, x)
}

// Reported: the inner a is a different variable, so assigning it does not
// make the outer a "assigned twice". Matching by name would miss this.
func TestShadowed(t *testing.T) {
	cfg := Config{Name: "x"}
	{
		a := recordPrefix("x")
		_ = a
	}
	a := cfg.Name
	b := cfg.Name
	require.Equal(t, a, b) // want `require.Equal compares a and b, which hold the same initialiser cfg.Name`
}

// Reported: what sits between the two definitions and the comparison calls
// nothing and assigns neither.
func TestAliasedInitQuietBetween(t *testing.T) {
	cfg := Config{Name: "x"}
	a := cfg.Name
	n := len("x")
	b := cfg.Name
	_ = n
	require.Equal(t, a, b) // want `require.Equal compares a and b, which hold the same initialiser cfg.Name`
}

// Not reported: a before/after snapshot. The call between may change what
// the initialiser reads, and the test asserts it did not.
func TestSnapshotAroundACall(t *testing.T) {
	cfg := &Config{Name: "x"}
	before := cfg.Name
	rewrite("cfg")
	after := cfg.Name
	require.Equal(t, before, after)
}

// Not reported: the call between the definitions comes after the first.
func TestSnapshotCallAfterBoth(t *testing.T) {
	cfg := &Config{Name: "x"}
	before := cfg.Name
	after := cfg.Name
	rewrite("cfg")
	require.Equal(t, before, after)
}

// Not reported: the two definitions sit in different blocks, as a snapshot
// taken outside a subtest and one taken inside it do.
func TestSnapshotInASubtest(t *testing.T) {
	cfg := &Config{Name: "x"}
	before := cfg.Name
	t.Run("revert", func(t *testing.T) {
		after := cfg.Name
		require.Equal(t, before, after)
	})
}

// Not reported: a call in the loop body before the comparison.
func TestSnapshotNestedCall(t *testing.T) {
	cfg := &Config{Fields: map[string]string{"cq": "x"}}
	plain := cfg.Fields
	other := cfg.Fields
	for name := range plain {
		rewrite(name)
		assert.Equal(t, plain[name], other[name])
	}
}

// Reported: the definitions and the comparison share a case clause.
func TestAliasedInitInACase(t *testing.T) {
	cfg := Config{Name: "x"}
	switch len(t.Name()) {
	case 0:
		a := cfg.Name
		b := cfg.Name
		require.Equal(t, a, b) // want `require.Equal compares a and b, which hold the same initialiser cfg.Name`
	}
}
