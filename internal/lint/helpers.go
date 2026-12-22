package lint

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

const (
	pkgGin    = "github.com/gin-gonic/gin"
	pkgGorm   = "gorm.io/gorm"
	pkgModule = "github.com/linusxiong/ggboard"
	pkgDB     = pkgModule + "/internal/db"
	pkgHTTPX  = pkgModule + "/internal/httpx"
	pkgMail   = pkgModule + "/internal/mail"
	pkgNotify = pkgModule + "/internal/notify"
)

func rule(name, doc string, run func(*pass)) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     name,
		Doc:      doc,
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(p *analysis.Pass) (any, error) {
			run(&pass{Pass: p, root: p.ResultOf[inspect.Analyzer].(*inspector.Inspector).Root()})
			return nil, nil
		},
	}
}

type pass struct {
	*analysis.Pass
	root   inspector.Cursor
	values map[types.Object]ast.Expr
}

func (p *pass) report(at ast.Node, mistake int, format string, args ...any) {
	p.Reportf(at.Pos(), "%s (MISTAKES #%d)", fmt.Sprintf(format, args...), mistake)
}

// inTest reports whether at is in a _test.go file.
func (p *pass) inTest(at ast.Node) bool {
	return strings.HasSuffix(p.Fset.Position(at.Pos()).Filename, "_test.go")
}

// calls yields every call expression.
func (p *pass) calls(yield func(inspector.Cursor, *ast.CallExpr) bool) {
	for c := range p.root.Preorder((*ast.CallExpr)(nil)) {
		if !yield(c, c.Node().(*ast.CallExpr)) {
			return
		}
	}
}

// callee returns the function or method a call names (nil for a call through a function value).
func (p *pass) callee(call *ast.CallExpr) *types.Func {
	fn, _ := typeutil.Callee(p.TypesInfo, call).(*types.Func)
	return fn
}

// isFunc reports whether fn is one of the package-level functions names of pkg.
func isFunc(fn *types.Func, pkg string, names ...string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkg && fn.Signature().Recv() == nil && slices.Contains(names, fn.Name())
}

// isMethod reports whether fn is one of the methods names of the type pkg.recv (or a pointer to it).
func isMethod(fn *types.Func, pkg, recv string, names ...string) bool {
	return fn != nil && fn.Signature().Recv() != nil && isNamed(fn.Signature().Recv().Type(), pkg, recv) && slices.Contains(names, fn.Name())
}

// isNamed reports whether t, or what it points to, is the type pkg.name.
func isNamed(t types.Type, pkg, name string) bool {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg && n.Obj().Name() == name
}

func (p *pass) constString(e ast.Expr) (string, bool) {
	tv := p.TypesInfo.Types[e]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// resolve returns the expression a local variable was given when that is its only assignment, or e itself. One step is
// enough for the "compute it, then pass it on" pairs the rules look for.
func (p *pass) resolve(e ast.Expr) ast.Expr {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return ast.Unparen(e)
	}
	if p.values == nil {
		p.values = map[types.Object]ast.Expr{}
		set := func(name *ast.Ident, value ast.Expr) {
			obj := p.TypesInfo.ObjectOf(name)
			if _, seen := p.values[obj]; seen {
				value = nil
			}
			p.values[obj] = value
		}
		for c := range p.root.Preorder((*ast.AssignStmt)(nil), (*ast.ValueSpec)(nil)) {
			switch n := c.Node().(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if name, ok := lhs.(*ast.Ident); ok {
						var value ast.Expr
						if len(n.Lhs) == len(n.Rhs) && (n.Tok == token.DEFINE || n.Tok == token.ASSIGN) {
							value = n.Rhs[i]
						}
						set(name, value)
					}
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if i < len(n.Values) && len(n.Names) == len(n.Values) {
						set(name, n.Values[i])
					}
				}
			}
		}
	}
	if v := p.values[p.TypesInfo.ObjectOf(id)]; v != nil {
		return ast.Unparen(v)
	}
	return id
}

// contains reports whether match is true for a node under n (n included).
func contains(n ast.Node, match func(ast.Node) bool) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if n != nil && !found {
			found = match(n)
		}
		return !found
	})
	return found
}

// ownNodes calls visit for the nodes of a function body, without those of the function literals inside it.
func ownNodes(body *ast.BlockStmt, visit func(ast.Node)) {
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if n != nil {
			visit(n)
		}
		return true
	})
}
