// Package mirror can be imported by other modules, which may hold a Syncer.
// From etcd's client/v3/mirror.
package mirror

type Syncer interface{ Sync() error }

type syncer struct{ rev int64 }

func (s *syncer) Sync() error { return nil }

func NewSyncer(rev int64) Syncer { return &syncer{rev: rev} } // want `sole-implementation: NewSyncer .* once there is a second implementation\. Other modules can import this package: if it is a library they use, the change breaks their code, so keep the interface and say that in a //gosloplint:ignore steer:sole-implementation$`
