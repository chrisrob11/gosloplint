// Package keeps holds copies whose shared function must keep something a
// plain move would lose.
package keeps

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

var errLint = errors.New("lint")

func check(n int) (int, []error) { return n, nil }

func checkStdin(n int) (bool, bool) {
	failed, hasErrors := false, false
	if n, errs := check(n); errs != nil {
		fmt.Fprintln(os.Stderr, "  FAILED:")
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, e.Error())
		}
		failed = true
		for _, err := range errs {
			hasErrors = hasErrors || !errors.Is(err, errLint)
		}
	} else {
		fmt.Printf("  SUCCESS: %d rules found\n", n)
	}
	fmt.Println()
	return failed, hasErrors
}

// checkFiles sums up over the files: a function that only returned the two
// would let a good file clear a bad one. From prometheus' promtool.
func checkFiles(files []int) (bool, bool) {
	failed, hasErrors := false, false
	for _, f := range files {
		if n, errs := check(f); errs != nil { // want `: move the shared statements into one function both call; pass failed and hasErrors in and return them, as these lines read their old values, or keep them on some path$`
			fmt.Fprintln(os.Stderr, "  FAILED:")
			for _, e := range errs {
				fmt.Fprintln(os.Stderr, e.Error())
			}
			failed = true
			for _, err := range errs {
				hasErrors = hasErrors || !errors.Is(err, errLint)
			}
		} else {
			fmt.Printf("  SUCCESS: %d rules found\n", n)
		}
		fmt.Println()
	}
	return failed, hasErrors
}

type command struct{ out, err *bytes.Buffer }

func (c *command) run() error { return nil }

func build(root string) (*command, []string, error) { return &command{}, []string{root}, nil }

func scanDir(root string, verbose bool) (string, error) {
	cmd, args, err := build(root)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "running scanner in", root)
	if verbose {
		fmt.Fprintln(os.Stderr, "run it as", args, len(args))
	}
	var stdout, stderr bytes.Buffer
	cmd.out, cmd.err = &stdout, &stderr
	err = cmd.run()
	if stdout.Len() == 0 {
		return "", fmt.Errorf("no output: %s", stderr.String())
	}
	return stdout.String(), err
}

// scanFile goes on after the error of the run, which says there are
// findings, but not after that of build. From gh-aw's poutine.go.
func scanFile(root, file string, verbose bool) (string, error) {
	cmd, args, err := build(root) // want `; return err, which later statements of the caller read; the error returned at line 87 ends each caller, and err does not: return the two as two results; return a pointer to stdout`
	if err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "running scanner in", root)
	if verbose {
		fmt.Fprintln(os.Stderr, "run it as", args, len(args))
	}
	var stdout, stderr bytes.Buffer
	cmd.out, cmd.err = &stdout, &stderr
	err = cmd.run()
	for range file {
		fmt.Println(file)
	}
	if err != nil && stdout.Len() > 0 {
		return stdout.String(), nil
	}
	return stderr.String(), err
}

// openDir's callers return the last error as they return the first, so one
// result holds both.
func openDir(root string, verbose bool) (string, error) {
	cmd, args, err := build(root)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "opening", root, len(root))
	for i, a := range args {
		fmt.Fprintln(os.Stderr, "argument", i, a, verbose)
	}
	cmd.out = new(bytes.Buffer)
	err = cmd.run()
	if err != nil {
		return "", err
	}
	return root, nil
}

func openFile(root string, verbose bool) (string, error) {
	cmd, args, err := build(root) // want `: move the shared statements into one function both call; return args and err, which later statements of the caller read$`
	if err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "opening", root, len(root))
	for i, a := range args {
		fmt.Fprintln(os.Stderr, "argument", i, a, verbose)
	}
	cmd.out = new(bytes.Buffer)
	err = cmd.run()
	if err != nil {
		return root + args[0], err
	}
	return root, nil
}

type liteStore struct {
	mu    sync.RWMutex
	cache map[string]int
	path  string
}

type bigStore struct {
	mu    sync.RWMutex
	cache map[string]int
	dsn   string
}

func (s *bigStore) lookup(name string) (int, error) {
	s.mu.RLock()
	if n, ok := s.cache[name]; ok {
		s.mu.RUnlock()
		return n, nil
	}
	s.mu.RUnlock()
	n := len(name) * 2
	if n == 0 {
		return 0, errors.New("no name")
	}
	s.mu.Lock()
	s.cache[name] = n
	s.mu.Unlock()
	return n, nil
}

// lookup's lock copied into the shared function would lock nothing. From
// radar's SQLiteStore.getOrCompileFilter.
func (s *liteStore) lookup(name string) (int, error) {
	s.mu.RLock() // want `; pass pointers to s.mu and s.cache, as no type parameter can read a field, never the values: s.mu must not be copied, and what a lock guards must be read while it is held$`
	if n, ok := s.cache[name]; ok {
		s.mu.RUnlock()
		return n, nil
	}
	s.mu.RUnlock()
	n := len(name) * 2
	if n == 0 {
		return 0, errors.New("no name")
	}
	s.mu.Lock()
	s.cache[name] = n
	s.mu.Unlock()
	return n, nil
}

type shards struct {
	readMu, writeMu sync.Mutex
	seen            map[string]int
}

func (s *shards) read(name string) int {
	s.readMu.Lock()
	n := s.seen[name] + len(name)*2
	if n > 100 {
		n = n%100 + len(name)
	}
	s.seen[name] = n
	s.seen[""] = n + len(s.seen)
	s.readMu.Unlock()
	return n
}

// write differs in its lock alone, which goes by pointer.
func (s *shards) write(name string) int {
	s.writeMu.Lock() // want `the copies differ at line \d+ \(.writeMu. here, .readMu. there\): take each as a parameter \(a value that must not be copied by pointer\)$`
	n := s.seen[name] + len(name)*2
	if n > 100 {
		n = n%100 + len(name)
	}
	s.seen[name] = n
	s.seen[""] = n + len(s.seen)
	s.writeMu.Unlock()
	return n
}

// One copy has the list from its package, the other from its caller, under
// one name: the function takes it.
var hosts = []string{"a", "b"}

func dialKnown(n int) (string, error) {
	for _, h := range hosts {
		if len(h) > n {
			continue
		}
		if _, err := os.Stat("/run/" + h + ".sock"); err != nil {
			fmt.Fprintln(os.Stderr, "dial", h, err)
			continue
		}
		if b, err := os.ReadFile("/run/" + h + ".pid"); err != nil || len(b) == 0 {
			fmt.Fprintln(os.Stderr, "no pid for", h, len(b), err)
			continue
		}
		fmt.Fprintln(os.Stderr, "dialled", h)
		return h, nil
	}
	return "", errLint
}

func dialGiven(hosts []string, n int) (string, error) {
	for _, h := range hosts { // want `the copies differ at line \d+ \(each copy has its own .hosts.\): take each as a parameter$`
		if len(h) > n {
			continue
		}
		if _, err := os.Stat("/run/" + h + ".sock"); err != nil {
			fmt.Fprintln(os.Stderr, "dial", h, err)
			continue
		}
		if b, err := os.ReadFile("/run/" + h + ".pid"); err != nil || len(b) == 0 {
			fmt.Fprintln(os.Stderr, "no pid for", h, len(b), err)
			continue
		}
		fmt.Fprintln(os.Stderr, "dialled", h)
		return h, nil
	}
	return "", errLint
}

// The copies write to two types through one interface.
func report(w *bytes.Buffer, names []string) {
	for i, n := range names {
		if n == "" {
			fmt.Fprint(w, "(no name)")
			continue
		}
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "%d: %s", i, n)
		if len(n) > 80 {
			fmt.Fprintf(w, " (%d letters over)", len(n)-80)
		}
	}
	if total := len(strings.Join(names, "")); total > 1000 {
		fmt.Fprintf(w, " in all %d letters, %d a name", total, total/len(names))
	}
	fmt.Fprint(w, "\n")
}

func reportFile(w *os.File, names []string) {
	for i, n := range names { // want `the copies differ at line \d+ \(.os.File. here, .bytes.Buffer. there for w\): take each as a parameter \(a type as a type parameter\)$`
		if n == "" {
			fmt.Fprint(w, "(no name)")
			continue
		}
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "%d: %s", i, n)
		if len(n) > 80 {
			fmt.Fprintf(w, " (%d letters over)", len(n)-80)
		}
	}
	if total := len(strings.Join(names, "")); total > 1000 {
		fmt.Fprintf(w, " in all %d letters, %d a name", total, total/len(names))
	}
	fmt.Fprint(w, "\n")
}

// The copies put the two lists they make together in two orders, so the
// last line stays in each. From
// magpie's matesFirst and matesLast.
func evenFirst(left []int, limit int) {
	even := func(x int) bool {
		if x < 0 || x > limit || x == limit/2 {
			return false
		}
		return x%2 == 0
	}
	var evens, others []int
	for _, x := range left {
		if even(x) {
			evens = append(evens, x)
		} else {
			others = append(others, x)
		}
	}
	copy(left, append(evens, others...))
}

func evenLast(left []int, limit int) {
	even := func(x int) bool { // want `lines \d+-337 duplicate lines \d+-319 of a.go \(evenFirst\): move the shared statements into one function both call; return evens and others, which later statements of the caller read$`
		if x < 0 || x > limit || x == limit/2 {
			return false
		}
		return x%2 == 0
	}
	var evens, others []int
	for _, x := range left {
		if even(x) {
			evens = append(evens, x)
		} else {
			others = append(others, x)
		}
	}
	copy(left, append(others, evens...))
}
