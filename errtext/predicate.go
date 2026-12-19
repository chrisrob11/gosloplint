package errtext

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"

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
// the call that last set the error is the library's or a package's that
// imports it, and "" otherwise. The text is the case alone, or ends in it
// after the quote or the "is" the library writes before it (pods "x" is
// forbidden). A package of this repository between the two that builds the
// text too (fmt.Errorf("forbidden: pods")) gets a sentinel as well.
func (c *checker) predicate(call *ast.CallExpr, src, text string) string {
	p := c.origin(call)
	if p == nil {
		return ""
	}
	text = fold(text)
	for _, cp := range clientPredicates {
		path := clientPath(p, cp.client)
		if before, ok := strings.CutSuffix(text, cp.text); path == "" || !ok ||
			before != "" && !strings.HasSuffix(before, `" `) && !strings.HasSuffix(before, "is ") {
			continue
		}
		pred := cp.pred + "(" + src + "), from " + path
		var m Messages
		if c.pass.ImportPackageFact(p, &m) && m.Local && slices.ContainsFunc(m.Built, func(b string) bool { return wordOf(b, text) }) {
			return fmt.Sprintf("package %s builds errors with this text and returns %s's too, so one match misses half: "+
				"declare a sentinel where it builds its own, return it (wrapped with %%w), and match either, errors.Is(%s, that sentinel) || %s",
				p.Path(), cp.client, src, pred)
		}
		return src + " comes from " + cp.client + ", whose errors carry this case in their type: match it with " + pred
	}
	return ""
}

// smithy is the module whose APIError carries an AWS service's error code.
const smithy = "github.com/aws/smithy-go"

// awsCode is the fix for text when it is an AWS error code (ExpiredToken,
// InvalidGrantException: one word in CamelCase) and the package imports
// an AWS SDK v2 service client or smithy-go: the SDK's errors carry the
// code in smithy.APIError, which errors.As reaches through any wrapping.
// A package that only loads AWS config and reaches AWS through another
// SDK (anthropic-sdk-go's bedrock) gets that SDK's error type, not
// smithy's. "" otherwise.
func (c *checker) awsCode(src, text string) string {
	if !codeShaped(text) || !slices.ContainsFunc(c.pass.Pkg.Imports(), func(p *types.Package) bool {
		return strings.HasPrefix(p.Path(), "github.com/aws/aws-sdk-go-v2/service/") || strings.HasPrefix(p.Path(), smithy)
	}) {
		return ""
	}
	return fmt.Sprintf("%q is an AWS error code, which the SDK's errors carry in smithy.APIError: match it with var ae smithy.APIError; errors.As(%s, &ae) && ae.ErrorCode() == %q, from %s",
		text, src, text, smithy)
}

// codeShaped reports whether text is one CamelCase word of letters and
// digits with two capitals or more, as AWS spells its error codes.
func codeShaped(text string) bool {
	upper := 0
	for _, r := range text {
		switch {
		case unicode.IsUpper(r):
			upper++
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			return false
		}
	}
	return upper >= 2 && text != "" && unicode.IsUpper(rune(text[0]))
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
	if fn := c.originFunc(call); fn != nil {
		return fn.Pkg()
	}
	return nil
}

// readPath reports whether the error call reads was last set by a read:
// a call named Read, ReadAll, ReadString, Recv, Decode, Next, Scan or
// Copy, whose io.EOF says the input ended. Text "EOF" in an error from
// elsewhere (a template parser's "unexpected EOF") is part of a message,
// not io.EOF, and errors.Is would never match it.
func (c *checker) readPath(call *ast.CallExpr) bool {
	fn := c.originFunc(call)
	if fn == nil {
		return false
	}
	for _, w := range []string{"Read", "Recv", "Decode", "Next", "Scan", "Copy", "Receive"} {
		if strings.HasPrefix(fn.Name(), w) {
			return true
		}
	}
	return false
}

// originFunc is the function whose call last set the error call reads,
// as origin describes, or nil.
func (c *checker) originFunc(call *ast.CallExpr) *types.Func {
	v := varOf(c.pass.TypesInfo, call.Fun.(*ast.SelectorExpr).X)
	if c.fn == nil || c.fn.Body == nil {
		return nil
	}
	return c.lastSet(v, c.fn.Body, call.Pos())
}

// lastSet is the function whose call last set v in body before pos, or nil.
func (c *checker) lastSet(v *types.Var, body *ast.BlockStmt, pos token.Pos) *types.Func {
	if v == nil {
		return nil
	}
	var last *types.Func
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil || n.Pos() >= pos {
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
					last = fn
				}
			}
		}
		return true
	})
	return last
}
