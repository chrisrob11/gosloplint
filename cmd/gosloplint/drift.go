package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"io"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/chrisrob11/gosloplint/internal/ignore"
)

// driftName is the check of `gosloplint exp drift`.
const driftName = "drift"

const driftUsage = `usage: gosloplint exp drift [flags] [packages]

Experimental: output and flags may change between minor versions.

Reports code that does one job in a different way from the rest of its
package (default: every package of the module holding the working
directory). Each finding points at a site of the minority form and names
the majority one:

  constant errors  fmt.Errorf("...") with no verb, inside a func, in a
                   package building its other constant errors with
                   errors.New: under -drift-share of at least -drift-min
                   sites. The other way round is not reported: errors.New
                   is the form for a constant message.
  sentinels        a constant error built afresh with the message of a
                   package-level sentinel the package already declares:
                   errors.Is cannot match it.

Generated and test files are skipped. It exits 1 on findings, 0 when clean
and 2 on an error. Flags:
`

// driftConfig is when exp drift reports a minority form.
type driftConfig struct {
	share float64
	least int
}

// driftCheck binds the flags of exp drift to fs, each prefixed with
// prefix, and returns its check.
func driftCheck(fs *flag.FlagSet, prefix string) expCheck {
	cfg := &driftConfig{}
	fs.Float64Var(&cfg.share, prefix+"drift-share", 0.2, "report a form used at fewer than this share of the sites doing its job")
	fs.IntVar(&cfg.least, prefix+"drift-min", 5, "report a minority form only among at least this many sites")
	return func(pkgs []*packages.Package, want map[string]bool) []expFinding {
		return drift(pkgs, *cfg, want)
	}
}

// runDrift is `gosloplint exp drift`.
func runDrift(args []string, stdout, stderr io.Writer) int {
	return runFindings(driftName, driftUsage, args, stdout, stderr, false, func(fs *flag.FlagSet) expCheck {
		return driftCheck(fs, "")
	})
}

// drift is the drift findings of pkgs in the packages want holds (all
// when nil).
func drift(pkgs []*packages.Package, cfg driftConfig, want map[string]bool) []expFinding {
	var out []expFinding
	for _, p := range basePackages(pkgs, want) {
		out = append(out, errorDrift(p, directives(p), cfg)...)
	}
	return out
}

// errorSite is a call building a constant error, inside a func.
type errorSite struct {
	call *ast.CallExpr
	form string // errors.New or fmt.Errorf
	msg  string
}

// constantError is the form and message of call when it builds an error
// from a constant message alone: errors.New(c), or fmt.Errorf(c) with no
// verb in c.
func constantError(info *types.Info, call *ast.CallExpr) (form, msg string, ok bool) {
	fn := typeutil.StaticCallee(info, call)
	if fn == nil || fn.Pkg() == nil || len(call.Args) != 1 {
		return "", "", false
	}
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "errors.New":
		form = "errors.New"
	case "fmt.Errorf":
		form = "fmt.Errorf"
	default:
		return "", "", false
	}
	tv := info.Types[call.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", "", false
	}
	msg = constant.StringVal(tv.Value)
	if form == "fmt.Errorf" && strings.Contains(msg, "%") {
		return "", "", false
	}
	return form, msg, true
}

// errorDrift is the constant-error and sentinel findings of p.
func errorDrift(p *packages.Package, dirs map[string][]*ignore.Directive, cfg driftConfig) []expFinding {
	sentinels := map[string]string{}
	var sites []errorSite
	for _, f := range sourceFiles(p) {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok || d.Tok != token.VAR {
						continue
					}
					for i, v := range vs.Values {
						if call, ok := ast.Unparen(v).(*ast.CallExpr); ok && i < len(vs.Names) {
							if _, msg, ok := constantError(p.TypesInfo, call); ok {
								if _, dup := sentinels[msg]; !dup {
									sentinels[msg] = vs.Names[i].Name
								}
							}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Body == nil {
					continue
				}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						if form, msg, ok := constantError(p.TypesInfo, call); ok {
							sites = append(sites, errorSite{call, form, msg})
						}
					}
					return true
				})
			}
		}
	}
	count := map[string]int{}
	for _, s := range sites {
		count[s.form]++
	}
	var out []expFinding
	report := func(at ast.Node, msg string) {
		pos := p.Fset.Position(at.Pos())
		if !ignored(p.Fset, dirs[pos.Filename], driftName, at.Pos()) {
			out = append(out, expFinding{pkg: p.PkgPath, check: driftName, pos: pos, msg: msg})
		}
	}
	total := count["errors.New"] + count["fmt.Errorf"]
	drifts := count["fmt.Errorf"] > 0 && total >= cfg.least && float64(count["fmt.Errorf"]) < cfg.share*float64(total)
	for _, s := range sites {
		if name, ok := sentinels[s.msg]; ok {
			report(s.call, fmt.Sprintf("%s builds the error %q afresh, but the package declares it as %s: return %s, so errors.Is matches it", s.form, s.msg, name, name))
			continue
		}
		if drifts && s.form == "fmt.Errorf" {
			report(s.call, fmt.Sprintf("fmt.Errorf builds a constant error, while %d of the package's %d constant errors use errors.New: use errors.New", count["errors.New"], total))
		}
	}
	return out
}
