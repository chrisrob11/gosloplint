// Package wal's Log has one implementation here and a recorder in
// mock/mockwal that has its methods by name without importing wal: a seam,
// so NewLog is not reported. From etcd's Storage and mockstorage.
package wal

type Log interface {
	Save(entries []string) error
	Sync() error
	Close() error
}

type file struct{}

func (*file) Save([]string) error { return nil }
func (*file) Sync() error         { return nil }
func (*file) Close() error        { return nil }

func NewLog() Log { return &file{} }
