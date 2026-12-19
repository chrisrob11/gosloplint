package testsleep

import (
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/chrisrob11/gosloplint/internal/testapi"
)

// bubble is the clause that offers action, a run of the test inside
// synctest.Test, or "" where the test cannot use it. It always carries the
// precondition: a goroutine blocked on real I/O is never durably blocked,
// so the bubble's clock stops and the test hangs until go test's timeout.
// A package whose own code reaches a socket or a process by default needs
// its fakes first, and is told so by name.
func bubble(pass *analysis.Pass, stack []ast.Node, action string) string {
	if !mayBubble(pass, stack) {
		return ""
	}
	if call := dialsOut(pass); call != "" {
		return ", or, after giving the code under test a fake for every network, process and file-watch dependency (this package uses " +
			call + ", and a goroutine blocked on real I/O stops the bubble's clock, so the test hangs), " + action
	}
	return ", or, " + action + " (everything it calls must stay in memory: fake any network, process or file-watch dependency first, as a " +
		"goroutine blocked on real I/O stops the bubble's clock and the test hangs)"
}

// mayBubble reports whether the test the sleep atop stack sits in could run
// inside synctest.Test as far as the test files show: the Go version has
// it, the file is no integration test, and neither the test nor a test
// helper it calls uses a real socket, process or database.
func mayBubble(pass *analysis.Pass, stack []ast.Node) bool {
	if !hasSynctest(pass, stack[len(stack)-1].Pos()) || endToEnd(pass, stack[0].(*ast.File)) {
		return false
	}
	helpers := map[types.Object]*ast.FuncDecl{}
	for _, f := range pass.Files {
		if !testapi.IsTestFile(pass.Fset, f) {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				helpers[pass.TypesInfo.Defs[fd.Name]] = fd
			}
		}
	}
	var root ast.Node = topFunc(stack)
	if top := topFunc(stack); top == nil || top.Recv != nil || !isEntry(top.Name.Name) {
		root = stack[0] // a fake or a helper: any test of the file may call it
	}
	return outsideGo(pass.TypesInfo, root, helpers, map[types.Object]bool{}) == ""
}

// dialsOut names what the package's own code, outside its tests, reaches a
// socket or a process with, or returns "".
func dialsOut(pass *analysis.Pass) string {
	for _, f := range pass.Files {
		if testapi.IsTestFile(pass.Fset, f) {
			continue
		}
		if call := outsideGo(pass.TypesInfo, f, nil, map[types.Object]bool{}); call != "" {
			return call
		}
	}
	return ""
}

// outsideGo names the first thing n, or a function in decls it reaches,
// uses that waits on something outside the Go scheduler, or returns "".
func outsideGo(info *types.Info, n ast.Node, decls map[types.Object]*ast.FuncDecl, seen map[types.Object]bool) string {
	found := ""
	ast.Inspect(n, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || found != "" {
			return found == ""
		}
		obj := info.Uses[id]
		if obj == nil || obj.Pkg() == nil || seen[obj] {
			return true
		}
		seen[obj] = true
		if fd := decls[obj]; fd != nil && fd.Body != nil {
			found = outsideGo(info, fd.Body, decls, seen)
		} else if realIO(obj) {
			found = obj.Pkg().Name() + "." + obj.Name()
			if fn, ok := obj.(*types.Func); ok && fn.Signature().Recv() != nil {
				found = types.TypeString(fn.Signature().Recv().Type(), (*types.Package).Name) + "." + obj.Name()
			}
		}
		return found == ""
	})
	return found
}

// realIO reports whether obj is a function, method or variable that reaches
// a socket, a process or a database.
func realIO(obj types.Object) bool {
	path, name := obj.Pkg().Path(), obj.Name()
	fn, _ := obj.(*types.Func)
	method := fn != nil && fn.Signature().Recv() != nil
	switch path {
	case "os/exec":
		return strings.HasPrefix(name, "Command")
	case "database/sql":
		return strings.HasPrefix(name, "Open")
	case "net":
		return strings.HasPrefix(name, "Listen") || strings.HasPrefix(name, "Dial") || strings.HasPrefix(name, "Lookup")
	case "net/http/httptest":
		return strings.Contains(name, "Server")
	case "net/http":
		switch name {
		case "DefaultClient", "DefaultTransport", "ListenAndServe", "ListenAndServeTLS":
			return true
		case "Do":
			return method
		case "Get", "Post", "PostForm", "Head":
			return fn != nil && (!method || strings.HasSuffix(fn.Signature().Recv().Type().String(), "http.Client"))
		}
		return false
	}
	for _, p := range []string{"google.golang.org/grpc", "github.com/testcontainers/", "github.com/jackc/pgx", "github.com/gorilla/websocket",
		"github.com/coder/websocket", "github.com/fsnotify/", "github.com/creack/pty"} {
		if strings.HasPrefix(path, p) && fn != nil {
			return true
		}
	}
	return false
}

// hasSynctest reports whether testing/synctest (Go 1.25) is there for the
// file at pos, by its build constraint's Go version, else its go.mod's. A
// package loaded with no version is taken as current.
func hasSynctest(pass *analysis.Pass, pos token.Pos) bool {
	v := pass.Pkg.GoVersion()
	for _, f := range pass.Files {
		if f.FileStart <= pos && pos < f.FileEnd && version.IsValid(pass.TypesInfo.FileVersions[f]) {
			v = pass.TypesInfo.FileVersions[f]
		}
	}
	return !version.IsValid(v) || version.Compare(v, "go1.25") >= 0
}
