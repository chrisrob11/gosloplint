// Package app is named as an owner of Code.
package app

import "errs"

func status(e *errs.Error) int {
	switch e.Code {
	case errs.NotFound:
		return 404
	}
	if e.Code != errs.Conflict {
		return 500
	}
	return 409
}

var _ = status
