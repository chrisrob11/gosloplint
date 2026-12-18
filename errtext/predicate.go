package errtext

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/types/typeutil"
)

// clientPredicates are the predicates of client libraries whose errors
// say what went wrong in their type, by the text that names the case: an
// error from the Kubernetes API that says "not found" is one
// apierrors.IsNotFound reports, through any wrapping.
var clientPredicates = []struct {
	client, text, pred string
}{
	{kubernetes, "not found", "apierrors.IsNotFound"},
	{kubernetes, "already exists", "apierrors.IsAlreadyExists"},
	{kubernetes, "forbidden", "apierrors.IsForbidden"},
	{kubernetes, "the object has been modified", "apierrors.IsConflict"},
	{kubernetes, "unauthorized", "apierrors.IsUnauthorized"},
	{docker, "cannot connect to the docker daemon", "client.IsErrConnectionFailed"},
	{docker, "is the docker daemon running", "client.IsErrConnectionFailed"},
}

// The clients of clientPredicates.
const (
	kubernetes = "the Kubernetes API"
	docker     = "the Docker client"
)

// apiErrors is the import path of the Kubernetes API's error predicates.
const apiErrors = "k8s.io/apimachinery/pkg/api/errors"

// dockerClients are the import paths of the Docker client package.
var dockerClients = []string{"github.com/docker/docker/client", "github.com/moby/moby/client"}

// predicate is the fix naming a client library's predicate for text, when
// the error call reads comes from that library: the call that last set
// the error, in the function, is the library's or a package's that
// imports it. "" otherwise.
func (c *checker) predicate(call *ast.CallExpr, src, text string) string {
	p := c.origin(call)
	if p == nil {
		return ""
	}
	text = fold(text)
	for _, cp := range clientPredicates {
		if path := clientPath(p, cp.client); path != "" && strings.Contains(text, cp.text) {
			return src + " comes from " + cp.client + ", whose errors carry this case in their type: match it with " +
				cp.pred + "(" + src + "), from " + path
		}
	}
	return ""
}

// clientPath is the import path of client's predicates when p is of
// client, or imports a package of it: a package under k8s.io/ for the
// Kubernetes API, the client package for Docker. "" otherwise.
func clientPath(p *types.Package, client string) string {
	for _, q := range append([]*types.Package{p}, p.Imports()...) {
		switch {
		case client == kubernetes && strings.HasPrefix(q.Path(), "k8s.io/"):
			return apiErrors
		case client == docker && slices.Contains(dockerClients, q.Path()):
			return q.Path()
		}
	}
	return ""
}

// origin is the package of the function whose call last set the error
// call reads, before call, in the function call sits in; nil when the
// error is not a local variable, or what last set it is not a call.
func (c *checker) origin(call *ast.CallExpr) *types.Package {
	v := varOf(c.pass.TypesInfo, call.Fun.(*ast.SelectorExpr).X)
	if v == nil || c.fn == nil || c.fn.Body == nil {
		return nil
	}
	var last *types.Package
	ast.Inspect(c.fn.Body, func(n ast.Node) bool {
		if n == nil || n.Pos() >= call.Pos() {
			return false
		}
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			id := identOf(l)
			if id == nil || c.pass.TypesInfo.Defs[id] != v && c.pass.TypesInfo.Uses[id] != v {
				continue
			}
			rhs := as.Rhs[0]
			if len(as.Rhs) == len(as.Lhs) {
				rhs = as.Rhs[i]
			}
			last = nil
			if rc, ok := ast.Unparen(rhs).(*ast.CallExpr); ok {
				if fn, ok := typeutil.Callee(c.pass.TypesInfo, rc).(*types.Func); ok && fn.Pkg() != nil {
					last = fn.Pkg()
				}
			}
		}
		return true
	})
	return last
}
