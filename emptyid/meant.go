package emptyid

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/chrisrob11/gosloplint/internal/camel"
)

// meantEmpty reports whether the guard st on name, of check, leaves on an
// empty value the code means to accept (a default named beside it, a flag,
// all inputs empty, a comment); for no-op, also in a function that drops by
// design, enriches a result it has begun or records a parsed name as a map
// key; for a nil error, in a removal that takes a missing target as done.
// A fail-open guard is never meant: an empty ID granted access is reported.
func (c *checker) meantEmpty(st *ast.IfStmt, name, check string, fn funcInfo) bool {
	if check == FailOpen {
		return false
	}
	if c.allEmpty(st.Cond) || c.orWithFlag(st.Cond) || c.orWithDefault(st.Cond, name) || c.commented(st, name) {
		return true
	}
	switch check {
	case NoOp:
		return !fn.promisesEffect() || fn.bestEffort() || c.nilGuarded(st.Cond) ||
			c.emptyPayload(st.Cond) || c.branchedElsewhere(st.Cond, name, fn) ||
			dropsWhenFull(fn.body) || c.enriches(st, fn.body) || c.recordsName(name, fn.body)
	case nilError:
		return fn.bestEffort() || fn.removes() && absentIsDone(fn.body) || fn.validates() || c.applicability(st.Cond) ||
			c.branchedElsewhere(st.Cond, name, fn) || c.lookupPassesAbsent(st, name, fn.body)
	}
	return false
}

// effectVerbs open the name of a function whose caller expects something
// done: stored, sent, written. A call of one that silently does nothing on
// an empty ID loses data no one hears of. Other functions with no results
// (a cache's remember, a scanner's forEach, an optional setting's ensure)
// have nothing to do for an empty ID, and returning is their answer.
var effectVerbs = map[string]bool{
	"save": true, "send": true, "write": true, "publish": true, "store": true, "persist": true, "insert": true,
	"upsert": true, "update": true, "create": true, "post": true, "push": true, "emit": true, "notify": true,
	"upload": true, "commit": true, "record": true, "bind": true, "register": true, "submit": true,
	"dispatch": true, "deliver": true, "broadcast": true,
}

// promisesEffect reports whether the function's name opens with one of
// effectVerbs.
func (fn funcInfo) promisesEffect() bool {
	words := camel.Words(fn.name)
	return len(words) > 0 && effectVerbs[strings.ToLower(words[0])]
}

// bestEffort reports whether the function's doc says it is best effort:
// its callers were told it may do nothing.
func (fn funcInfo) bestEffort() bool {
	doc := strings.ToLower(strings.Join(strings.Fields(fn.doc), " "))
	return strings.Contains(doc, "best effort") || strings.Contains(doc, "best-effort")
}

// emptyPayload reports whether cond, an || chain, also tests for emptiness
// a value that is not an ID (a message's text, the rows to write): the
// guard says there is nothing to send, and the ID is one part of that.
func (c *checker) emptyPayload(cond ast.Expr) bool {
	return slices.ContainsFunc(chain(cond, token.LOR), func(e ast.Expr) bool {
		v := c.emptied(e)
		if v == nil {
			return false
		}
		name, ok := exprName(untrimmed(v))
		return ok && !c.looksLikeIdentifier(name) && !addresses(name)
	})
}

// addresses reports whether name is of something that says where or what,
// as an ID does: a scope's type, a root directory, a path.
func addresses(name string) bool {
	words := camel.Words(name)
	if len(words) == 0 {
		return false
	}
	switch strings.ToLower(words[len(words)-1]) {
	case "type", "kind", "root", "dir", "path", "namespace", "address", "addr", "url", "host", "prefix", "ref":
		return true
	}
	return false
}

// nilGuarded reports whether cond, an || chain, also tests a value for
// nil: one guard for every input the function cannot work without (no
// turn, no chat, no bus), which says "nothing to do here", not "an ID was
// lost".
func (c *checker) nilGuarded(cond ast.Expr) bool {
	for _, e := range chain(cond, token.LOR) {
		if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.EQL && (isNilIdent(b.X) || isNilIdent(b.Y)) {
			return true
		}
	}
	return false
}

func isNilIdent(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

// validates reports whether the function is a validator: its name starts
// validate, verify or check and its one result is an error. Its nil says
// "nothing wrong with this value", and an empty value is one it has nothing
// to check in; whether one is required is the caller's choice, and making
// the validator reject it breaks every caller that leaves the value out.
func (fn funcInfo) validates() bool {
	words := camel.Words(fn.name)
	if len(words) == 0 || fn.sig.Results().Len() != 1 {
		return false
	}
	switch strings.ToLower(words[0]) {
	case "validate", "verify", "check":
		return true
	}
	return false
}

// applicability reports whether cond joins the empty test with || to a
// test of something else against a constant (item.Kind != KindCreate ||
// item.Create.Key == ""): the guard first asks whether the check applies,
// and an empty value is one more case it does not apply to.
func (c *checker) applicability(cond ast.Expr) bool {
	return slices.ContainsFunc(chain(cond, token.LOR), func(e ast.Expr) bool {
		bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
		if !ok || bin.Op != token.NEQ {
			return false
		}
		for _, side := range []ast.Expr{bin.X, bin.Y} {
			if v := c.pass.TypesInfo.Types[side].Value; v != nil && !isEmptyString(c.pass, side) {
				return true
			}
		}
		return false
	})
}

// branchedElsewhere reports whether the guarded value is a struct field
// that another function of the package also tests for emptiness
// (tc.workerID != ""): empty is a state of the field the code knows and
// handles, such as "no worker started yet", not a value a caller dropped.
func (c *checker) branchedElsewhere(cond ast.Expr, name string, fn funcInfo) bool {
	field := c.guardedField(cond, name)
	if field == nil {
		return false
	}
	found := false
	for _, file := range c.pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if found || n == fn.body {
				return false
			}
			bin, ok := n.(*ast.BinaryExpr)
			if !ok || bin.Op != token.EQL && bin.Op != token.NEQ {
				return true
			}
			for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
				if sel, ok := ast.Unparen(pair[0]).(*ast.SelectorExpr); ok && isEmptyString(c.pass, pair[1]) &&
					c.pass.TypesInfo.Uses[sel.Sel] == field {
					found = true
				}
			}
			return !found
		})
	}
	return found
}

// guardedField returns the struct field cond tests for emptiness under
// name, or nil when the guarded value is not a field.
func (c *checker) guardedField(cond ast.Expr, name string) types.Object {
	var field types.Object
	ast.Inspect(cond, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || field != nil {
			return field == nil
		}
		if n, ok := exprName(sel); ok && n == name {
			if v, ok := c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok && v.IsField() {
				field = v
			}
		}
		return true
	})
	return field
}

// lookupPassesAbsent reports whether, after the guard st, the function
// looks the value up and returns nil again when nothing is found (lock :=
// locks.Get(tabID); if lock == nil { return nil }): an empty value would
// find nothing and pass the same way, so the guard is a shortcut, and an
// error there would reject what the function accepts.
func (c *checker) lookupPassesAbsent(st *ast.IfStmt, name string, body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := map[types.Object]bool{}
	after := false
	for _, s := range body.List {
		if s == st {
			after = true
			continue
		}
		if !after {
			continue
		}
		switch s := s.(type) {
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 && mentions(s.Rhs[0], name) {
				for _, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						found[c.pass.TypesInfo.ObjectOf(id)] = true
					}
				}
			}
		case *ast.IfStmt:
			if c.absentTest(s.Cond, found) && returnsAllNil(c.pass.TypesInfo, s.Body) {
				return true
			}
		}
	}
	return false
}

// mentions reports whether e reads the value named name.
func mentions(e ast.Expr, name string) bool {
	hit := false
	ast.Inspect(e, func(n ast.Node) bool {
		if x, ok := n.(ast.Expr); ok && !hit {
			if n, ok := exprName(x); ok && n == name {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

// absentTest reports whether cond is v == nil or !v for a v in found.
func (c *checker) absentTest(cond ast.Expr, found map[types.Object]bool) bool {
	cond = ast.Unparen(cond)
	if not, ok := cond.(*ast.UnaryExpr); ok && not.Op == token.NOT {
		id, ok := ast.Unparen(not.X).(*ast.Ident)
		return ok && found[c.pass.TypesInfo.ObjectOf(id)]
	}
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.EQL {
		return false
	}
	for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		if id, ok := ast.Unparen(pair[0]).(*ast.Ident); ok && found[c.pass.TypesInfo.ObjectOf(id)] &&
			c.pass.TypesInfo.Types[pair[1]].IsNil() {
			return true
		}
	}
	return false
}

// returnsAllNil reports whether body ends in a return of nothing but nils.
func returnsAllNil(info *types.Info, body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return false
	}
	ret, ok := body.List[len(body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) == 0 {
		return false
	}
	for _, r := range ret.Results {
		if !info.Types[r].IsNil() {
			return false
		}
	}
	return true
}

// allEmpty reports whether cond is two or more tests joined by &&, each of
// them an emptiness test (x == "", len(x) == 0, x == nil): the call has
// nothing to do only when all its inputs are empty, and the ID is one.
func (c *checker) allEmpty(cond ast.Expr) bool {
	ops := chain(cond, token.LAND)
	return len(ops) > 1 && !slices.ContainsFunc(ops, func(e ast.Expr) bool { return !c.emptinessTest(e) })
}

// emptinessTest reports whether e is x == "", len(x) == 0 or x == nil.
func (c *checker) emptinessTest(e ast.Expr) bool {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || bin.Op != token.EQL {
		return false
	}
	for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
		if _, isLen := lenArg(c.pass, pair[0]); isEmptyString(c.pass, pair[1]) || isLen && isZero(c.pass, pair[1]) ||
			c.pass.TypesInfo.Types[pair[1]].IsNil() {
			return true
		}
	}
	return false
}

// orWithFlag reports whether cond joins the empty test with || to a flag
// read from a field or method, negated or not (!settings.PromoteScope,
// !t.ready.Load()): the call is already a no-op when the feature is off or
// the state not reached, and an empty value is one more case of the same.
// A bare bool parameter (!ok) is not one: it may be anything.
func (c *checker) orWithFlag(cond ast.Expr) bool {
	return slices.ContainsFunc(chain(cond, token.LOR), func(e ast.Expr) bool {
		if t := c.pass.TypesInfo.TypeOf(e); t == nil || !types.Identical(t.Underlying(), types.Typ[types.Bool]) {
			return false
		}
		e = ast.Unparen(e)
		if not, ok := e.(*ast.UnaryExpr); ok && not.Op == token.NOT {
			e = ast.Unparen(not.X)
		}
		if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 0 {
			e = call.Fun
		}
		_, ok := e.(*ast.SelectorExpr)
		return ok
	})
}

// orWithDefault reports whether cond joins the empty test with || to a
// test of the same value against a non-empty constant (name == "" ||
// name == "host", name == "" || name == PresetDefault): empty is one of the
// defaults the guard names, not a dropped value.
func (c *checker) orWithDefault(cond ast.Expr, name string) bool {
	return slices.ContainsFunc(chain(cond, token.LOR), func(e ast.Expr) bool {
		bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
		if !ok || bin.Op != token.EQL {
			return false
		}
		for _, pair := range [2][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
			v := c.pass.TypesInfo.Types[pair[1]].Value
			if n, ok := exprName(pair[0]); ok && n == name && v != nil && !isEmptyString(c.pass, pair[1]) {
				return true
			}
		}
		return false
	})
}

// chain is the operands of e joined by op, flattened.
func chain(e ast.Expr, op token.Token) []ast.Expr {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || bin.Op != op {
		return []ast.Expr{e}
	}
	return append(chain(bin.X, op), chain(bin.Y, op)...)
}

// commented reports whether a comment says what the empty value means: one
// on its own line inside the guard's body ("// Root node."), or one right
// above the guard that speaks of the empty value ("an empty id means no
// assertion") or names it ("node_name is set once the pod is scheduled").
func (c *checker) commented(st *ast.IfStmt, name string) bool {
	if c.file == nil {
		return false
	}
	line := c.pass.Fset.Position(st.Pos()).Line
	words := camel.Words(name[strings.LastIndex(name, ".")+1:])
	field := strings.ToLower(strings.Join(words, ""))
	for _, g := range c.file.Comments {
		if st.Body.Lbrace < g.Pos() && g.End() < st.Body.Rbrace && c.pass.Fset.Position(g.Pos()).Line > line {
			return true
		}
		if c.pass.Fset.Position(g.End()).Line != line-1 {
			continue
		}
		text := strings.ToLower(g.Text())
		squashed := strings.NewReplacer("_", "", "-", "", " ", "").Replace(text)
		if strings.Contains(text, "empty") || len(words) > 1 && strings.Contains(squashed, field) {
			return true
		}
	}
	return false
}

// dropsWhenFull reports whether body sends on a channel in a select with a
// default: a fire-and-forget call that drops its request when the queue is
// full, by design, so an empty one dropped too is no new silence.
func dropsWhenFull(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectStmt)
		if !ok || found {
			return !found
		}
		send, dflt := false, false
		for _, cl := range sel.Body.List {
			cc := cl.(*ast.CommClause)
			_, isSend := cc.Comm.(*ast.SendStmt)
			send, dflt = send || isSend, dflt || cc.Comm == nil
		}
		found = send && dflt
		return !found
	})
	return found
}

// enriches reports whether a statement of body before the guard st stores
// into a field or a map entry (result["code"] = code): the call has begun
// filling in its output, and the guard stops adding optional parts of it,
// as each of several "if missing, stop" steps does.
func (c *checker) enriches(st *ast.IfStmt, body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	for _, s := range body.List {
		if s == st {
			return false
		}
		as, ok := s.(*ast.AssignStmt)
		if !ok || as.Tok != token.ASSIGN {
			continue
		}
		for _, l := range as.Lhs {
			switch ast.Unparen(l).(type) {
			case *ast.IndexExpr, *ast.SelectorExpr:
				return true
			}
		}
	}
	return false
}

// recordsName reports whether name ends in the word name and body uses it
// as a map key (dst[name] = true, sideOf[name]): a parsed name recorded as
// data, where an empty one is a value to filter out, not a dropped ID.
func (c *checker) recordsName(name string, body *ast.BlockStmt) bool {
	words := camel.Words(name)
	if len(words) == 0 || body == nil {
		return false
	}
	last := strings.ToLower(words[len(words)-1])
	return (last == "name" || last == "names") && c.keysMap(body, name)
}

// absentIsDone reports whether body takes a missing target as done: it
// reads a not-found status or error (http.StatusNotFound, fs.ErrNotExist,
// apierrors.IsNotFound), so the removal is idempotent and nothing to
// remove is success.
func absentIsDone(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !found {
			found = strings.Contains(id.Name, "NotFound") || strings.Contains(id.Name, "NotExist")
		}
		return !found
	})
	return found
}

// limiter reports whether the function, or the type it is a method of,
// is a rate limiter: a word of either is limit, limiter, throttle, rate or
// bucket.
func (fn funcInfo) limiter() bool {
	for _, w := range append(camel.Words(fn.name), camel.Words(fn.recv)...) {
		switch strings.ToLower(w) {
		case "limit", "limiter", "throttle", "throttler", "rate", "bucket":
			return true
		}
	}
	return false
}
