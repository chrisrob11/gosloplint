// Package store owns the raw codes but not errs.Code.
package store

import "errs"

func raw(code int) bool { return code == 1007 || code == 1020 }

func coded(c errs.Code) bool {
	return c == errs.Timeout // want `c == errs.Timeout decides what errs.Code means outside its owner \(errs/..., app\)`
}

var _, _ = raw, coded
