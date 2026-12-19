package uow

import "example.com/mod/internal/domain"

type Work interface {
	Remotes() domain.Remotes
	Close() error
}

func Show(n domain.Notes) string { return n.Read() }
