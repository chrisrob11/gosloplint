package main

import "testing"

const gostraySrc = `package gs

import (
	"errors"
	"os"
)

func early(fail bool) (int, error) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if fail {
		return 0, errors.New("fail")
	}
	return <-ch, nil
}

func never() {
	done := make(chan struct{}, 0)
	go func() { done <- struct{}{} }()
}

func offEnd(wait bool) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if wait {
		<-ch
	}
}

func waited() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return <-ch
}

func buffered(fail bool) error {
	ch := make(chan int, 1)
	go func() { ch <- 1 }()
	if fail {
		return errors.New("fail")
	}
	<-ch
	return nil
}

func escapes(fail bool) error {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if fail {
		drain(ch)
		return errors.New("fail")
	}
	<-ch
	return nil
}

func drain(ch chan int) { <-ch }

func panics(fail bool) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if fail {
		panic("fail")
	}
	if !fail {
		os.Exit(1)
	}
	return <-ch
}

func ranged() int {
	ch := make(chan int)
	go func() {
		ch <- 1
		close(ch)
	}()
	n := 0
	for v := range ch {
		n += v
	}
	return n
}

func looped(n int) {
	ch := make(chan int)
	for i := 0; i < n; i++ {
		go func() { ch <- i }()
	}
}

func selected(stop chan struct{}) error {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case <-ch:
		return nil
	case <-stop:
		return errors.New("stopped")
	}
}

func ignored() {
	ch := make(chan int)
	//gosloplint:ignore exp:gostray the process exits next
	go func() { ch <- 1 }()
}
`

func TestGostray(t *testing.T) {
	sloppyModule(t, map[string]string{
		"gs/gs.go":      gostraySrc,
		"gs/gs_test.go": "package gs\n\nfunc leak() {\n\tch := make(chan int)\n\tgo func() { ch <- 1 }()\n}\n",
	})
	sloppyFinds(t, []string{
		"gs/gs.go:10:2: goroutine sends on unbuffered ch, but the return at line 12 leaves without receiving it: the goroutine blocks forever",
		"gs/gs.go:19:2: goroutine sends on unbuffered done, which its spawner never receives from",
		"gs/gs.go:24:2: goroutine sends on unbuffered ch, but the return at line 28 leaves",
		"gs/gs.go:93:2: goroutine sends on unbuffered ch, but the return at line 98 leaves",
	}, "-checks", "gostray", "./...")
}
