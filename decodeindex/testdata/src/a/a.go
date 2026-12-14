package a

import (
	"errors"
	"fmt"
	"log"
)

type Tuple []any

type Subspace struct{}

func (Subspace) Unpack(k []byte) (Tuple, error) { return nil, nil }

// Pack is not a decoder.
func (Subspace) Pack(t Tuple) []byte { return nil }

// UnpackMap returns a map, which has no layout by position.
func (Subspace) UnpackMap(k []byte) (map[int]any, error) { return nil, nil }

func Unpack(k []byte) ([]string, bool) { return nil, true }

func skipOnContinue(root Subspace, keys [][]byte) {
	for _, k := range keys {
		tup, err := root.Unpack(k)
		if err != nil || len(tup) < 2 {
			continue
		}
		_ = tup[0] // want `tup\[0\] indexes what Unpack decoded, but the guard on line 26 exits silently \(continue\)`
		_ = tup[1] // want `tup\[1\] indexes what Unpack decoded`
	}
}

func skipOnReturnNil(root Subspace, k []byte) error {
	tup, err := root.Unpack(k)
	if err != nil {
		return nil
	}
	_ = tup[0] // want `exits silently \(return nil\)`
	return nil
}

func skipOnZeroValues(root Subspace, k []byte) (string, int, error) {
	tup, err := root.Unpack(k)
	if err != nil {
		return "", 0, nil
	}
	s, _ := tup[len(tup)-1].(string) // want `exits silently \(return "", 0, nil\)`
	return s, 0, nil
}

type rec struct{ id string }

func skipOnEmptyStruct(root Subspace, k []byte) (rec, bool) {
	var tup, err = root.Unpack(k)
	if err != nil {
		return rec{}, false
	}
	return rec{id: tup[0].(string)}, true // want `exits silently \(return rec\{\}, false\)`
}

func skipOnBreak(root Subspace, keys [][]byte) {
	for _, k := range keys {
		tup, _ := root.Unpack(k)
		if len(tup) == 0 {
			break
		}
		_ = tup[0] // want `exits silently \(break\)`
	}
}

func bareReturn(root Subspace, k []byte) {
	tup, _ := root.Unpack(k)
	if 2 > len(tup) {
		return
	}
	_ = tup[1] // want `exits silently \(return\)`
}

func packageFunc(k []byte) string {
	parts, ok := Unpack(k)
	if len(parts) != 3 && ok {
		return ""
	}
	return parts[2] // want `parts\[2\] indexes what Unpack decoded`
}

// The tests below must not be reported.

func loudError(root Subspace, k []byte) error {
	tup, err := root.Unpack(k)
	if err != nil {
		return fmt.Errorf("bad key %x: %w", k, err)
	}
	_ = tup[0]
	return nil
}

func loudPanic(root Subspace, k []byte) {
	tup, err := root.Unpack(k)
	if err != nil {
		panic(err)
	}
	_ = tup[0]
}

func logsFirst(root Subspace, keys [][]byte) {
	for _, k := range keys {
		tup, err := root.Unpack(k)
		if err != nil {
			log.Printf("corrupt key %x", k)
			continue
		}
		_ = tup[0]
	}
}

// A loud guard beside a silent one makes the read loud.
func loudAndSilent(root Subspace, k []byte) error {
	tup, err := root.Unpack(k)
	if err != nil {
		return err
	}
	if len(tup) == 0 {
		return nil
	}
	_ = tup[0]
	return nil
}

func unguarded(root Subspace, k []byte) {
	tup, _ := root.Unpack(k)
	_ = tup[0]
}

func guardAfterRead(root Subspace, k []byte) error {
	tup, err := root.Unpack(k)
	_ = tup[0]
	if err != nil {
		return nil
	}
	return nil
}

func readInsideBranch(root Subspace, k []byte) any {
	tup, _ := root.Unpack(k)
	if len(tup) > 1 {
		return tup[1]
	}
	return nil
}

// A guard on another error variable is not this decode's guard.
func otherErr(root Subspace, k []byte, lastErr error) error {
	tup, err := root.Unpack(k)
	if lastErr != nil {
		return nil
	}
	_ = err
	_ = tup[0]
	return nil
}

func notADecoder(root Subspace, t Tuple, xs []string) {
	k := root.Pack(t)
	if len(k) == 0 {
		return
	}
	_ = k[0]
	if len(xs) == 0 {
		return
	}
	_ = xs[0]
}

func mapResult(root Subspace, k []byte) any {
	m, err := root.UnpackMap(k)
	if err != nil {
		return nil
	}
	return m[0]
}

func sliceAndRange(root Subspace, k []byte) {
	tup, err := root.Unpack(k)
	if err != nil {
		return
	}
	for range tup[1:] {
	}
}

func returnsSentinel(root Subspace, k []byte) error {
	tup, err := root.Unpack(k)
	if err != nil {
		return errors.ErrUnsupported
	}
	_ = tup[0]
	return nil
}

func nonZero(root Subspace, k []byte) (int, bool) {
	tup, err := root.Unpack(k)
	if err != nil {
		return -1, true
	}
	return len(tup[0].(string)), false
}

func errEqualsNil(root Subspace, k []byte) {
	tup, err := root.Unpack(k)
	if err == nil {
		return
	}
	_ = tup[0]
}

// Function literals at package level are checked too.
var lit = func(root Subspace, k []byte) {
	tup, err := root.Unpack(k)
	if err != nil {
		return
	}
	_ = tup[0] // want `exits silently \(return\)`
}

var _ = []any{skipOnContinue, skipOnReturnNil, skipOnZeroValues, skipOnEmptyStruct, skipOnBreak, bareReturn, packageFunc,
	loudError, loudPanic, logsFirst, loudAndSilent, unguarded, guardAfterRead, readInsideBranch, otherErr, notADecoder,
	mapResult, sliceAndRange, returnsSentinel, nonZero, errEqualsNil, lit}
