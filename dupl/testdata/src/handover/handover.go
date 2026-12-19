// Package handover copies runs that one function could share only by
// handing back more than a value, or not at all. Each pair is the shape of
// one in a scored repository.
package handover

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync/atomic"
)

type attr struct{ name, value string }

// openTag and openCell start a builder the caller goes on writing: returned
// by value, its next write panics. From larkcli's html5BlockStartTag.render.
func openTag(attrs []attr) string {
	var b strings.Builder
	b.WriteByte('<')
	b.WriteString("block")
	for _, a := range attrs {
		if a.name == "" || len(a.value) > 100 {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		b.WriteString(`="`)
		b.WriteString(strings.ReplaceAll(a.value, `"`, "&quot;"))
		b.WriteByte('"')
	}
	b.WriteString("/>")
	return b.String()
}

func openCell(attrs []attr) string {
	var b strings.Builder // want `; return a pointer to b, which later statements of the caller read: its type must not be copied once used; the copies differ at line \d+ \(."cell". here, ."block". there\)`
	b.WriteByte('<')
	b.WriteString("cell")
	for _, a := range attrs {
		if a.name == "" || len(a.value) > 100 {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		b.WriteString(`="`)
		b.WriteString(strings.ReplaceAll(a.value, `"`, "&quot;"))
		b.WriteByte('"')
	}
	fmt.Fprintf(&b, "></%d>", len(attrs))
	return b.String()
}

type gate struct{ open atomic.Bool }

// runKimi and runDevin hand a literal the variables they read later: a
// copy would leave the literal setting its own. From multica's kimi.go.
func runKimi(lines []string) (string, error) {
	var g gate
	count := 0
	onLine := func(s string) {
		if g.open.Load() && strings.TrimSpace(s) != "" {
			count++
		} else if len(s) > 80 {
			fmt.Println("skipped", len(s), count+1)
		}
	}
	for i, l := range lines {
		if len(l) > i*2 {
			onLine(strings.ToLower(l) + "\n")
		}
	}
	g.open.Store(true)
	return fmt.Sprint(count), nil
}

func runDevin(lines []string) (string, error) {
	var g gate // want `; return a pointer to g, which later statements of the caller read: its type must not be copied once used; return count too, by pointer if the function literal here that uses it can still run after these lines$`
	count := 0
	onLine := func(s string) {
		if g.open.Load() && strings.TrimSpace(s) != "" {
			count++
		} else if len(s) > 80 {
			fmt.Println("skipped", len(s), count+1)
		}
	}
	for i, l := range lines {
		if len(l) > i*2 {
			onLine(strings.ToLower(l) + "\n")
		}
	}
	if g.open.Load() {
		return "", errors.New("open")
	}
	return fmt.Sprint(count), nil
}

type conn struct{ w io.Writer }

// replyError is nil once the reply is sent.
func (c *conn) replyError(msg string) error {
	_, err := fmt.Fprintln(c.w, msg)
	return err
}

// subscribe and unsubscribe return the reply's error, nil when it was
// sent, to mean stop. From tuios' handleUnsubscribePTY.
func (c *conn) subscribe(ids map[string]int, id string) error {
	if id = strings.TrimSpace(id); id == "" {
		return c.replyError("no session")
	}
	n, ok := ids[id]
	if !ok || n < 0 {
		return c.replyError("session " + id + " not found")
	}
	if _, err := fmt.Fprintln(c.w, id, n+1); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	ids[id] = n + 1
	return nil
}

func (c *conn) unsubscribe(ids map[string]int, id string) error {
	if id = strings.TrimSpace(id); id == "" { // want `; the returns at lines \d+ and \d+ must still end each caller, so return what is returned there too, and a bool each caller checks; return n, which later statements of the caller read; pass id in and return it, as these lines read its old value, or keep it on some path`
		return c.replyError("no session")
	}
	n, ok := ids[id]
	if !ok || n < 0 {
		return c.replyError("session " + id + " not found")
	}
	if _, err := fmt.Fprintln(c.w, id, n+1); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	delete(ids, id)
	return nil
}

// printAliases and printAccounts end a branch with the error of a write,
// nil when it worked. From magpie's gatewayKeyAliases.
func printAliases(w io.Writer, ids []string, all bool) error {
	names := append([]string(nil), ids...)
	sort.Strings(names)
	if all || len(names) == 0 {
		_, err := fmt.Fprintln(w, "every alias", len(names), strings.Join(names, ", "))
		return err
	}
	for i := range names {
		names[i] = strings.ToUpper(names[i]) + ":"
	}
	_, err := fmt.Fprintln(w, names)
	return err
}

func printAccounts(w io.Writer, ids []string, all bool) error {
	names := append([]string(nil), ids...) // want `; the return at line \d+ must still end each caller, so return what is returned there too, and a bool each caller checks; return names, which`
	sort.Strings(names)
	if all || len(names) == 0 {
		_, err := fmt.Fprintln(w, "every alias", len(names), strings.Join(names, ", "))
		return err
	}
	for i := range names {
		names[i] = strings.ToUpper(names[i]) + ":"
	}
	os.Exit(len(names))
	return nil
}

type slack struct{ n int }

type ding struct{ n int }

type services struct {
	slack *slack
	ding  *ding
}

// redeemSlack and redeemDing first ask whether their service is set: in an
// interface parameter a nil *ding is not nil. From multica's slack.go.
func (s services) redeemSlack(w io.Writer, tokens []string) int {
	if s.slack == nil {
		fmt.Fprintln(w, "not configured")
		return 0
	}
	total := 0
	for i, t := range tokens {
		if t = strings.TrimSpace(t); t != "" && len(t) > i*2 {
			total += len(t)
		}
	}
	fmt.Fprintln(w, "redeemed", total, "of", len(tokens))
	return total + 1
}

func (s services) redeemDing(w io.Writer, tokens []string) int {
	if s.ding == nil { // want `; test s.ding for nil in each caller and pass the answer, reading its fields only where it is not nil$`
		fmt.Fprintln(w, "not configured")
		return 0
	}
	total := 0
	for i, t := range tokens {
		if t = strings.TrimSpace(t); t != "" && len(t) > i*2 {
			total += len(t)
		}
	}
	fmt.Fprintln(w, "redeemed", total, "of", len(tokens))
	return total + 1
}

// tagBody and cellBody differ in how they start, so the range begins after
// the builder is declared: a function of it takes the builder by pointer.
func tagBody(attrs []attr) string {
	var b strings.Builder
	fmt.Fprint(&b, "<tag>", len(attrs), "\n")
	for i, a := range attrs {
		if a.name == "" || len(a.value) > 100*i {
			continue
		}
		b.WriteString(strings.ToUpper(a.name))
		b.WriteString(strings.ReplaceAll(a.value, "&", "&amp;"))
	}
	b.WriteString("\n\n")
	return strings.TrimSpace(b.String()) + "!"
}

func cellBody(attrs []attr, n int) string {
	var b strings.Builder
	if n > 3 {
		b.Grow(n)
	}
	for i, a := range attrs { // want `: move the shared statements into one function both call; pass a pointer to b, which these lines change in place$`
		if a.name == "" || len(a.value) > 100*i {
			continue
		}
		b.WriteString(strings.ToUpper(a.name))
		b.WriteString(strings.ReplaceAll(a.value, "&", "&amp;"))
	}
	b.WriteString("\n\n")
	return strings.TrimSpace(b.String()) + "!"
}
