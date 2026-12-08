package main

import "testing"

// clkSrc takes a clock as a field and a random source as a package
// variable, then reads the ambient ones beside them.
const clkSrc = `package clk

import (
	"math/rand"
	"time"
)

type Server struct {
	now func() time.Time
}

var src = rand.New(rand.NewSource(time.Now().UnixNano()))

var defaultNow = func() time.Time { return time.Now() }

type fixed struct{}

func (fixed) Now() time.Time { return time.Now() }

func wall() time.Time { return time.Now() }

type stamp struct{}

func (stamp) Now() int64 { return time.Now().UnixNano() }

func (s *Server) Expired(t time.Time) bool {
	return time.Now().After(t)
}

func (s *Server) Elapsed() time.Duration {
	start := time.Now()
	s.Expired(start.Add(0))
	return time.Since(start)
}

func (s *Server) Timed() time.Duration {
	start := time.Now()
	return time.Since(start)
}

func (s *Server) Pick() int {
	return rand.Intn(3)
}

func (s *Server) Left(t time.Time) time.Duration {
	//gosloplint:ignore exp:ambient the deadline is the caller's
	return time.Until(t)
}
`

// plainSrc takes no clock or source: its ambient reads are reported only
// when a flag names it.
const plainSrc = `package plain

import (
	"math/rand/v2"
	"time"
)

func Stamp(d time.Duration) time.Time { return time.Now().Add(d) }

func Roll() int { return rand.IntN(6) }
`

func TestAmbient(t *testing.T) {
	sloppyModule(t, map[string]string{
		"clk/clk.go":       clkSrc,
		"clk/clk_test.go":  "package clk\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestNow(t *testing.T) { _ = time.Now() }\n",
		"plain/plain.go":   plainSrc,
		"cmd/tool/main.go": "package main\n\nimport \"time\"\n\ntype app struct{ now func() time.Time }\n\nfunc main() { _ = app{}; _ = time.Now() }\n",
	})
	clk := []string{
		"clk/clk.go:27:9: time.Now reads the ambient clock in a package that takes a clock elsewhere: take the clock as a parameter or field",
		"clk/clk.go:31:11: time.Now reads the ambient clock in a package",
		"clk/clk.go:33:9: time.Since reads the ambient clock in a package",
		"clk/clk.go:42:9: rand.Intn reads the ambient random source in a package that takes a random source elsewhere",
	}
	clkAll := []string{
		"clk/clk.go:27:9: time.Now reads the ambient clock in this package",
		"clk/clk.go:31:11: time.Now reads the ambient clock in this package",
		"clk/clk.go:33:9: time.Since reads the ambient clock in this package",
		"clk/clk.go:42:9: rand.Intn reads the ambient random source in this package",
	}
	plain := []string{
		"plain/plain.go:8:48: time.Now reads the ambient clock in this package",
		"plain/plain.go:10:26: rand.IntN reads the ambient random source in this package",
	}
	sloppyFinds(t, clk, "-checks", "ambient", "./...")
	sloppyFinds(t, plain, "-checks", "ambient", "-ambient-pkgs", "example.com/m/plain", "./plain")
	sloppyFinds(t, append(clkAll, plain...), "-checks", "ambient", "-ambient-all", "./...")
}
