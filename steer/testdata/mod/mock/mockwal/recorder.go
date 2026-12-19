// Package mockwal records the calls a Log gets, for tests of its users.
package mockwal

type Recorder struct{ Calls []string }

func (r *Recorder) Save([]string) error { r.Calls = append(r.Calls, "Save"); return nil }
func (r *Recorder) Sync() error         { r.Calls = append(r.Calls, "Sync"); return nil }
func (r *Recorder) Close() error        { r.Calls = append(r.Calls, "Close"); return nil }
