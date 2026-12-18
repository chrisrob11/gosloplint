package a

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wireVersion, protocolV3 = 3, 3

func TestConstAsserts(t *testing.T) {
	assert.True(t, true)         // want `const-assert: assert.True is given only literals \(true\)`
	assert.False(t, 1 > 2)       // want `const-assert: assert.False is given only literals \(1 > 2\)`
	assert.NoError(t, nil)       // want `const-assert: assert.NoError is given only literals \(nil\), so it passes whatever the code does`
	assert.NotNil(t, 1)          // want `const-assert: assert.NotNil is given only literals \(1\)`
	require.Equal(t, 1, 0x1)     // want `const-assert: require.Equal is given only literals \(1 and 0x1\)`
	assert.NotEqual(t, "a", "b") // want `const-assert: assert.NotEqual is given only literals \("a" and "b"\)`
	assert.New(t).True(!false)   // want `const-assert: assert.True is given only literals \(!false\)`
	if false {                   // want `const-assert: the condition false is always false, so the check inside it never runs: compare a result of the code under test, or delete the block`
		t.Fatal("never")
	}
	if 1 > 2 || (3 < 1) { // want `const-assert: the condition 1 > 2 \|\| \(3 < 1\) is always false`
		t.Error("never")
	}
}

func TestConstAssertsThatFailAreNotReported(t *testing.T) {
	// A literal assertion that always fails is a "never get here": it fails
	// the test whenever it runs, so the test can fail.
	if query() != nil {
		assert.True(t, false, "unreachable")
		require.Equal(t, 1, 2)
		assert.NotNil(t, nil)
		assert.NotEqual(t, "a", "a")
	}
	// An always-true condition runs its body every time, and the body
	// decides the outcome: here the scoping idiom keeps err to the block.
	if _, err := load("missing"); true {
		checkOK(t, err != nil)
	}
	if true {
		t.Fatal("always runs")
	}
	// 1 and 1.0 are an int and a float64 to testify, which it never finds
	// equal, so this one is left alone rather than guessed at.
	assert.NotEqual(t, 1, 1.0)
}

func TestConstAssertsNotReported(t *testing.T) {
	got := query()
	// Named constants agreeing is a real check of two declarations.
	assert.Equal(t, wireVersion, protocolV3)
	// Build constants differ by platform.
	if runtime.GOOS == "plan9" {
		t.Fatal("unsupported")
	}
	// x == x is selfassert's.
	assert.True(t, 1 == 1)
	require.Equal(t, 1, 1)
	if 1 != 1 {
		t.Fatal("never")
	}
	// A constant switch off of a test is a skip, not a check.
	if true {
		t.Skip("disabled")
	}
	// A constant condition whose body cannot fail checks nothing anyway.
	if false {
		t.Log("never")
	}
	assert.True(t, len(got) == 0)
	assert.Equal(t, 0, len(got))
	assert.Nil(t, got)
}
