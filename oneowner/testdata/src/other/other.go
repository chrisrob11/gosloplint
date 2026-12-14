// Package other owns nothing.
package other

import (
	"errs"
	e2 "errs"
)

type fdbError struct{ code int }

func (f fdbError) Code() int { return f.code }

const TooOld = 1007

func decisions(err *errs.Error, f fdbError, errCode int, c errs.Code) bool {
	switch err.Code { // want `a switch on err.Code decides what errs.Code means outside its owner \(errs/..., app\): ask the owner package instead`
	case errs.NotFound:
		return false
	}
	if errs.Timeout == c { // want `errs.Timeout == c decides what errs.Code means`
		return true
	}
	if c != e2.Conflict { // want `c != e2.Conflict decides what errs.Code means`
		return true
	}
	if f.Code() == 1007 { // want `f.Code\(\) == 1007 decides what 1007 means outside its owner \(store\)`
		return true
	}
	switch errCode { // want `a switch on errCode decides what 1020 means outside its owner \(store\)`
	case 1, 1020:
		return true
	}
	return f.code == TooOld // want `f.code == TooOld decides what 1007 means`
}

// The shapes below are not decisions this analyzer reports.

type OID int

func notDecisions(a, b errs.Code, oid int, code int, sub string) (bool, map[errs.Code]string) {
	same := a == b               // two variables
	pass := carry(errs.Conflict) // a constant passed along
	table := map[errs.Code]string{errs.NotFound: "not found"}
	_ = oid == 1007        // a subject that is not a code
	_ = code == 1021       // a value outside the set
	_ = code > 1007        // not an equality
	_ = sub == "1007"      // not an integer
	_ = errs.NotFound == 1 // constant against constant
	switch a {             // no constant case
	case b:
	}
	switch {
	case same:
	}
	var x any = a
	switch x.(type) {
	case errs.Code:
	}
	return same || pass, table
}

func carry(c errs.Code) bool { return c > 0 }

var _, _ = decisions, notDecisions
