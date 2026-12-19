package a

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"mylib/check"
)

func TestEmpty(t *testing.T) {} // want `no-assert: TestEmpty runs no code under test`

func TestOnlyLogs(t *testing.T) { // want `no-assert: TestOnlyLogs calls no`
	got := query()
	if len(got) != 1 {
		t.Logf("got %v", got)
	}
	fmt.Println(got)
}

func TestCallsAQuietHelper(t *testing.T) { // want `no-assert: TestCallsAQuietHelper calls no`
	show(t, query())
}

// show takes t but only logs.
func show(t *testing.T, v any) {
	t.Helper()
	t.Log(v)
}

func TestSubtests(t *testing.T) {
	t.Run("empty", func(t *testing.T) {}) // want `empty-subtest: subtest "empty" runs no code under test`
	t.Run("logs", func(t *testing.T) {    // want `empty-subtest: subtest "logs" calls no`
		t.Log(query())
	})
	name := "computed"
	t.Run(name, func(t *testing.T) { // want `empty-subtest: subtest calls no`
		_ = query()
	})
	t.Run("asserts", func(t *testing.T) {
		assert.NotEmpty(t, query())
	})
	t.Run("skips", func(t *testing.T) {
		t.Skip("later")
	})
	t.Run("smoke", func(_ *testing.T) {
		_ = query()
	})
	t.Run("groups", func(t *testing.T) {
		t.Run("inner", func(t *testing.T) {
			t.Error("x")
		})
	})
	var got []string
	t.Run("feeds the parent", func(t *testing.T) {
		got = query()
	})
	if len(got) != 0 {
		t.Fatal(got)
	}
}

// Each test below can fail, and none is reported.

func TestErrors(t *testing.T) { t.Errorf("x") }

func TestFailNow(t *testing.T) { t.FailNow() }

func TestTestify(t *testing.T) { assert.Equal(t, 1, len(query())) }

func TestTestifyMethods(t *testing.T) {
	is := assert.New(t)
	is.NoError(loadErr())
}

func TestHelperInTheNonTestFile(t *testing.T) { checkOK(t, len(query()) == 0) }

func TestHelperChain(t *testing.T) { outer(t) }

func outer(t *testing.T) { inner(t) }

func inner(tb testing.TB) { tb.Fatal("x") }

func TestHelperFromAnotherPackage(t *testing.T) {
	// The analyzer cannot read it, so it may fail the test.
	fmt.Fprint(writer{t}, "x")
}

type writer struct{ t *testing.T }

func (w writer) Write(p []byte) (int, error) { w.t.Error(string(p)); return len(p), nil }

func TestStoredInAFake(t *testing.T) {
	f := &fake{t: t}
	use(f)
}

type fake struct{ t *testing.T }

type store interface{ get() }

func (f *fake) get() { f.t.Error("unexpected call") }

func use(s store) { s.get() }

func TestMethodOnAHarness(t *testing.T) {
	h := harness{t}
	h.check(query())
}

type harness struct{ t *testing.T }

func (h harness) check(v []string) {
	if v == nil {
		h.t.Error("nil")
	}
}

func TestMethodValue(t *testing.T) {
	report := t.Errorf
	report("x")
}

func TestPanics(t *testing.T) {
	if query() != nil {
		panic("x")
	}
}

func TestExits(t *testing.T) {
	if query() != nil {
		log.Fatal("x")
	}
	os.Exit(0)
}

func TestFuncValue(t *testing.T) {
	cases := []struct{ check func([]string) }{{check: func([]string) {}}}
	for _, c := range cases {
		c.check(query())
	}
}

func TestSubtestByName(t *testing.T) { t.Run("x", subtestBody) }

func subtestBody(t *testing.T) {}

func TestSkipsWhenShort(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	_ = query()
}

func TestAssertFuncs(t *testing.T) { check.That(len(query()) == 0) } // want `no-assert: TestAssertFuncs calls no`

func TestAssertMethods(t *testing.T) { check.Suite{}.Holds(true) } // want `no-assert: TestAssertMethods calls no`

func TestBlank(_ *testing.T) { _ = query() }

func TestUnnamed(*testing.T) { _ = query() }

// Regression for a crash: calling it must not panic.
func TestDoesNotPanic(t *testing.T) { _ = query() }

func TestRaces(t *testing.T) {
	go query() // run under the race detector
	_ = query()
}

func Testlowercase(t *testing.T) { _ = query() }

func BenchmarkQuery(b *testing.B) {
	for range b.N {
		_ = query()
	}
}

func FuzzQuery(f *testing.F) {
	f.Fuzz(func(t *testing.T, s string) { _ = s })
}

func ExampleConfig() {
	fmt.Println("x")
	// Output: x
}

func TestMain(m *testing.M) { os.Exit(m.Run()) }

func TestRecursiveHelper(t *testing.T) { countdown(t, 3) }

func countdown(t *testing.T, n int) {
	if n == 0 {
		t.Fatal("done")
	}
	countdown(t, n-1)
}

func TestGenericHelper(t *testing.T) { same(t, 1, 1) }

func same[T comparable](t *testing.T, a, b T) {
	if a != b {
		t.Error(a, b)
	}
}

func TestAppendedToASlice(t *testing.T) {
	var all []*testing.T
	all = append(all, t)
	_ = all
}

func TestSavesWithMust(t *testing.T) { MustSave("x") }

func TestCompiles(t *testing.T) { _ = regexp.MustCompile("a") }

func TestMustangIsNotMust(t *testing.T) { _ = Mustang() } // want `no-assert: TestMustangIsNotMust calls no`

// mustShow is a test file's Must helper, so it is judged by its body.
func mustShow(t *testing.T, v any) { t.Logf("%v", v) }

func TestQuietMustHelper(t *testing.T) { mustShow(t, query()) } // want `no-assert: TestQuietMustHelper calls no`

func TestConcurrentQueries(t *testing.T) {
	go query()
	_ = query()
}

func TestSafeToCall(t *testing.T) {
	// Every method is safe to call without panicking.
	_ = query()
}

func TestSubtestSmoke(t *testing.T) {
	t.Run("save", func(t *testing.T) { MustSave("x") })
	t.Run("no panicking", func(t *testing.T) { _ = query() })
	t.Run("quiet", func(t *testing.T) { _ = query() }) // want `empty-subtest: subtest "quiet" calls no`
}

// Smoke tests that say so by name or comment: a stress or soak run, a nil
// receiver or argument.

func TestStressRapidCreateRemove(t *testing.T) { _ = query() }

func TestLongRun(t *testing.T) {
	// Soak: runs the loop long enough to surface leaks under -race.
	_ = query()
}

func TestSetAttr_NilSpan(t *testing.T) { MustSave("") }

func TestNilEngineEnqueue(t *testing.T) { _ = query() }

// A method called on a nil pointer, asserting nothing, says it is safe on
// nil: the only way the test can fail is the panic it guards against.

func TestTrimmerMarkIsNoop(t *testing.T) {
	var tr *Config
	tr.Normalize()
}

func TestNormalizeOnConvertedNil(t *testing.T) {
	(*Config)(nil).Normalize()
}

func TestNormalizeOnAssignedNil(t *testing.T) {
	c := (*Config)(nil)
	c.Normalize()
}

func TestSubtestNilReceivers(t *testing.T) {
	t.Run("unwrap is safe", func(t *testing.T) {
		var c *Config
		c.Normalize()
	})
}

func TestNormalizeOnAValue(t *testing.T) { // want `no-assert: TestNormalizeOnAValue calls no`
	c := &Config{}
	c.Normalize()
}

// A test of nothing but compile-time interface checks checks nothing at run
// time: the build does it whether the test runs or not.

type stringer interface{ String() string }

type osFS struct{}

func (osFS) String() string { return "" }

func TestOsFSImplementsStringer(t *testing.T) { // want `no-assert: TestOsFSImplementsStringer only holds a compile-time interface check, which the build does whether the test runs or not: move the var _ line to package level beside the type, where it documents the contract, and delete the test`
	var _ stringer = osFS{}
	var _ stringer = (*osFS)(nil)
}

// Not reported: a test made only of compile-time signature assertions is a
// named record that an API keeps its shape; it fails the build when the
// shape changes, which is its point.
func TestFacadeSignaturesRemainAvailable(t *testing.T) {
	var _ func() []string = query
	var _ osFS = osFS{}
	var _ stringer = osFS{}
}

// Still reported: subtests that compute a result and drop it, or say in a
// comment that they assert nothing.
func TestSetManyRegressions(t *testing.T) {
	t.Run("invalid status rejected upfront", func(t *testing.T) { // want `empty-subtest: subtest "invalid status rejected upfront" calls no`
		var rejected bool
		for _, s := range query() {
			if s == "" {
				rejected = true
				break
			}
		}
		_ = rejected
	})
	t.Run("non-default backend skips inference", func(t *testing.T) { // want `empty-subtest: subtest "non-default backend skips inference" calls no`
		_ = query() // No assertion: documenting the gate.
	})
}

func TestInterfaceCheckAndMore(t *testing.T) { // want `no-assert: TestInterfaceCheckAndMore calls no`
	var _ stringer = osFS{}
	_ = query()
}

// TestHelperProcess is run as a subprocess by a test that asserts on it.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER") != "1" {
		return
	}
	_ = query()
}

func TestGatedButNotFirst(t *testing.T) { // want `no-assert: TestGatedButNotFirst calls no`
	_ = query()
	if os.Getenv("GO_WANT_HELPER") != "1" {
		return
	}
}

func TestGatedOnAnotherCall(t *testing.T) { // want `no-assert: TestGatedOnAnotherCall calls no`
	if fmt.Sprint(1) != "1" {
		return
	}
	_ = query()
}

func TestGatedOnAnotherOsCall(t *testing.T) { // want `no-assert: TestGatedOnAnotherOsCall calls no`
	if os.Getpagesize() == 0 {
		return
	}
	_ = query()
}

func TestGatedOnALocalGetenv(t *testing.T) { // want `no-assert: TestGatedOnALocalGetenv calls no`
	if Getenv("GO_WANT_HELPER") != "1" {
		return
	}
	_ = query()
}

// A test that uses t cannot name it _: it is told the other ways to say
// what it checks (the want below spells the word with a dot, as a comment
// in the body naming it would mark the test as one that checks only that).

func TestUsesT(t *testing.T) { // want `no-assert: TestUsesT calls no t.Error, t.Fatal or assertion, directly or through a helper, so it passes whatever the code does: assert on a result; if it only checks for a .anic, say so in a comment on it \("must not .anic"\), or assert the side effect the code must not have`
	t.Parallel()
	_ = query()
}

// Not reported: the subtests of a test that guards against a panic each
// check only that their case does not panic.
func TestWrappedNilDoesNotPanic(t *testing.T) {
	t.Run("hash", func(t *testing.T) { _ = query() })
}

// Not reported: a subtest that is a compile-time interface assertion
// fails the build when broken.
func TestEngine(t *testing.T) {
	t.Run("implements stringer", func(t *testing.T) {
		var _ stringer = osFS{}
	})
}

// Not reported: building a list of an interface's implementations is a
// compile-time check of the closed set.
type shape interface{ shape() }

type square struct{}

func (square) shape() {}

type circle struct{}

func (circle) shape() {}

func TestShapeClosedSet(t *testing.T) {
	shapes := []shape{square{}, circle{}}
	for _, s := range shapes {
		s.shape()
	}
}

// Not reported: goroutines that run and are waited for assert under -race.
type waitGroup struct{}

func (*waitGroup) Add(int) {}
func (*waitGroup) Done()   {}
func (*waitGroup) Wait()   {}

func TestSpecThreadSafetyTimeLocation(t *testing.T) {
	var wait waitGroup
	for range 20 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_ = query()
		}()
	}
	wait.Wait()
}

// From gh-aw: t.Parallel says how the test runs, so the test still holds
// nothing but a compile-time check, and is told to move it.
func TestOsFSImplementsStringerInParallel(t *testing.T) { // want `no-assert: TestOsFSImplementsStringerInParallel only holds a compile-time interface check`
	t.Parallel()
	var _ stringer = (*osFS)(nil)
}

// A test of nothing but t.Parallel checks nothing, and is no compile-time
// check either.
func TestOnlyParallel(t *testing.T) { // want `no-assert: TestOnlyParallel runs no code under test`
	t.Parallel()
}

// TB is a package's own testing interface, as etcd's testutil declares, so
// its helpers run under testing and its own harness.
type TB interface {
	Errorf(format string, args ...any)
	FailNow()
	Helper()
}

// afterTest fails the test through TB when goroutines leaked.
func afterTest(t TB) {
	t.Helper()
	if leaked() {
		t.Errorf("leaked goroutines")
	}
}

func leaked() bool { return false }

// From etcd: the deferred helper asserts through the package's TB.
func TestSampleLeak(t *testing.T) {
	defer afterTest(t)
	_ = leaked()
}

// logger has an Errorf but no FailNow: logging through it fails nothing.
type logger interface {
	Errorf(format string, args ...any)
}

func logLeak(l logger) { l.Errorf("leaked") }

func TestLogsOnly(t *testing.T) { // want `no-assert: TestLogsOnly calls no t.Error`
	var l logger
	logLeak(l)
}

// From etcd: an empty test with a TODO has no result to assert on.
func TestFeatureGateOverrideDefault(t *testing.T) { // want `no-assert: TestFeatureGateOverrideDefault runs no code under test, so it passes whatever the code does: call the code its name promises to check and assert on the result, or delete the test$`
	// TODO: write this test.
}

// From gh-aw: a body that only logs calls no code.
func TestLipglossStyling(t *testing.T) { // want `no-assert: TestLipglossStyling runs no code under test`
	t.Log("styling is applied by the console package")
}

func TestLipglossCases(t *testing.T) {
	t.Run("logs", func(t *testing.T) { // want `empty-subtest: subtest "logs" runs no code under test, so it passes whatever the code does: .* or delete it`
		t.Logf("%d styles", len("ab"))
	})
}
