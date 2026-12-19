package fixture

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

type failure struct{ class, reason string }

type manifest struct {
	mu            sync.Mutex
	frozen        bool
	run, pending  *failure
	name, trailer string
}

// setRun and setPending write after the run they share: a shared function
// holding the lock and its defer would let go of it before that write.
func (m *manifest) setRun(class, reason string) error {
	if m == nil {
		return errors.New("nil")
	}
	if class == "" {
		return fmt.Errorf("invalid class %q", class)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.frozen {
		return errors.New("frozen")
	}
	if m.run != nil {
		if m.run.class == class {
			return nil
		}
		return fmt.Errorf("already set to %q, cannot change to %q", m.run.class, class)
	}
	m.run = &failure{class, reason}
	return nil
}

func (m *manifest) setPending(class, reason string) error {
	if m == nil { // want `lines 46-63 duplicate lines 24-41 of a.go \(manifest.setRun\): move lines 54-63 into one function both call, and leave .defer m.mu.Unlock\(\). \(line 53\) in each copy: in a shared function it would run when that function returns, before the statements that need it; the return at line 59 must still end each caller, so also return a bool each caller checks; the copies differ at line 57 \(.pending. here, .run. there\) and one more place: take each as a parameter, never one copy's for both$`
		return errors.New("nil")
	}
	if class == "" {
		return fmt.Errorf("invalid class %q", class)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.frozen {
		return errors.New("frozen")
	}
	if m.pending != nil {
		if m.pending.class == class {
			return nil
		}
		return fmt.Errorf("already set to %q, cannot change to %q", m.pending.class, class)
	}
	m.pending = &failure{reason: reason, class: class}
	m.trailer = reason
	return nil
}

// readName and readTrailer open, check and defer a close, and little more:
// no side of the defer is worth a function, so the rest goes in as a func.
func (m *manifest) readName(dir string) (string, error) {
	m.mu.Lock()
	f, err := os.Open(dir + "/name")
	defer func() {
		if cerr := f.Close(); cerr != nil {
			fmt.Println("close", dir, cerr)
		}
		m.mu.Unlock()
	}()
	var head [64]byte
	n := len(dir) % 64
	m.name = string(head[:n])
	if err != nil {
		return m.name, err
	}
	rest, err := io.ReadAll(f)
	return m.name + string(rest), err
}

func (m *manifest) readTrailer(dir string) (string, error) {
	m.mu.Lock() // want `lines 90-99 duplicate lines 71-80 of a.go \(manifest.readName\): move the shared statements into one function that takes what follows them in each copy as a func and calls it last: the defer \(line 92\) runs when its function returns, so a function of these lines alone would run it before the statements that need it$`
	f, err := os.Open(dir + "/name")
	defer func() {
		if cerr := f.Close(); cerr != nil {
			fmt.Println("close", dir, cerr)
		}
		m.mu.Unlock()
	}()
	var head [64]byte
	n := len(dir) % 64
	m.trailer, m.name = string(head[:n]), ""
	_, err = io.Copy(io.Discard, f)
	return strings.TrimSpace(m.trailer), err
}

// countOpen and countClosed are copies to their last statement, defer and
// all: one function both call defers it at the same moment.
func (m *manifest) countOpen(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	if len(b) == 0 || m.frozen {
		return 0, nil
	}
	return strings.Count(string(b), "open"), nil
}

func (m *manifest) countClosed(path string) (int, error) {
	f, err := os.Open(path) // want `lines 124-136 duplicate lines 108-120 of a.go \(manifest.countOpen\): move the shared statements into one function both call; the copies differ at line 136 \(.\"closed\". here, .\"open\". there\): take each as a parameter, never one copy's for both$`
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	if len(b) == 0 || m.frozen {
		return 0, nil
	}
	return strings.Count(string(b), "closed"), nil
}
