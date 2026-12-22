package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

var batchSize = rule("batchsize",
	"bulk inserts size their batches by bound parameters (db.CreateBatched, db.BatchRows)",
	func(p *pass) {
		for _, call := range p.calls {
			if p.inTest(call) || !isMethod(p.callee(call), pkgGorm, "DB", "CreateInBatches") {
				continue
			}
			size, ok := p.resolve(call.Args[1]).(*ast.CallExpr)
			if !ok || !isFunc(p.callee(size), pkgDB, "BatchRows") {
				p.report(call, 355, "a fixed batch size ignores the number of columns, and SQLite binds parameters in quadratic time; use db.CreateBatched, or db.BatchRows for the size")
			}
		}
	})

// queryArgs are the *gorm.DB methods whose arguments end up in SQL text or as bound parameters.
var queryArgs = []string{
	"Where", "Or", "Not", "Having", "Joins", "Raw", "Exec", "First", "Last", "Take", "Find", "Delete", "Order", "Group", "Select",
	"Table", "Update", "UpdateColumn",
}

var sqlTime = rule("sqltime",
	"a time is bound to a query as time.Time, not as formatted text",
	func(p *pass) {
		for _, call := range p.calls {
			fn := p.callee(call)
			if !isMethod(fn, pkgGorm, "DB", queryArgs...) && !isFunc(fn, pkgGorm, "Expr") {
				continue
			}
			for _, arg := range call.Args {
				if text, ok := p.resolve(arg).(*ast.CallExpr); ok && isMethod(p.callee(text), "time", "Time", "Format", "String") {
					p.report(arg, 19, "the driver writes times in its own text format, so a formatted one compares wrongly; pass the time.Time (model.Day for date columns)")
				}
			}
		}
	})

var rawSQL = rule("rawsql",
	"identifiers joined into SQL are quoted for the driver",
	func(p *pass) {
		for _, call := range p.calls {
			fn := p.callee(call)
			gorm := isMethod(fn, pkgGorm, "DB", "Raw", "Exec")
			std := isMethod(fn, "database/sql", "DB", "Exec", "ExecContext", "Query", "QueryContext", "QueryRow", "QueryRowContext") ||
				isMethod(fn, "database/sql", "Tx", "Exec", "ExecContext", "Query", "QueryContext", "QueryRow", "QueryRowContext")
			if p.inTest(call) || !gorm && !std {
				continue
			}
			for _, arg := range call.Args {
				sum, ok := p.resolve(arg).(*ast.BinaryExpr)
				if !ok || sum.Op != token.ADD {
					continue
				}
				if part := p.unquoted(sum); part != nil {
					p.report(part, 248, "%s is joined into SQL as it is; a name read from a schema or a request is input: quote it for the driver, and bind values as parameters", types.ExprString(part))
				}
				break // only the statement itself; the rest are bound
			}
		}
	})

// unquoted returns the first operand of a string sum that is neither a constant nor the result of a quoting function.
func (p *pass) unquoted(e ast.Expr) ast.Expr {
	e = ast.Unparen(e)
	if p.TypesInfo.Types[e].Value != nil {
		return nil
	}
	if sum, ok := e.(*ast.BinaryExpr); ok && sum.Op == token.ADD {
		if part := p.unquoted(sum.X); part != nil {
			return part
		}
		return p.unquoted(sum.Y)
	}
	if call, ok := p.resolve(e).(*ast.CallExpr); ok {
		if fn := p.callee(call); fn != nil && strings.Contains(strings.ToLower(fn.Name()), "quote") {
			return nil
		}
	}
	return e
}

// scanMethods fill their first argument from rows.
var scanMethods = []string{"First", "Last", "Take", "Find", "Scan", "FirstOrInit", "FirstOrCreate"}

var gormEmbedded = rule("gormembedded",
	"a struct GORM scans into embeds exported types only",
	func(p *pass) {
		for _, call := range p.calls {
			if !isMethod(p.callee(call), pkgGorm, "DB", scanMethods...) || len(call.Args) == 0 {
				continue
			}
			t := p.TypesInfo.TypeOf(call.Args[0])
			for {
				switch u := types.Unalias(t).Underlying().(type) {
				case *types.Pointer:
					t = u.Elem()
					continue
				case *types.Slice:
					t = u.Elem()
					continue
				case *types.Struct:
					for i := range u.NumFields() {
						f := u.Field(i)
						_, isStruct := f.Type().Underlying().(*types.Struct)
						if f.Embedded() && !f.Exported() && isStruct {
							p.report(call.Args[0], 96, "GORM skips the embedded unexported type %s, so its columns stay zero; embed an exported type or name the fields", f.Name())
						}
					}
				}
				break
			}
		}
	})

var gormReuse = rule("gormreuse",
	"each First/Take/Last reads into a fresh struct: a primary key left in it becomes a condition",
	func(p *pass) {
		for c := range p.root.Preorder((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
			var body *ast.BlockStmt
			switch f := c.Node().(type) {
			case *ast.FuncDecl:
				body = f.Body
			case *ast.FuncLit:
				body = f.Body
			}
			if body != nil {
				p.reusedDest(body)
			}
		}
	})

// reusedDest walks one function in source order. A struct a query has filled counts as used until it is assigned again.
// Reading the same row once more is fine (the key it holds is the one asked for), so the conditions have to differ.
func (p *pass) reusedDest(body *ast.BlockStmt) {
	filled := map[types.Object]string{}
	ownNodes(body, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if star, ok := lhs.(*ast.StarExpr); ok {
					lhs = star.X
				}
				if id, ok := lhs.(*ast.Ident); ok {
					delete(filled, p.TypesInfo.ObjectOf(id))
				}
			}
		case *ast.CallExpr:
			if !isMethod(p.callee(n), pkgGorm, "DB", "First", "Last", "Take") || len(n.Args) == 0 {
				return
			}
			addr, ok := ast.Unparen(n.Args[0]).(*ast.UnaryExpr)
			if !ok || addr.Op != token.AND {
				return
			}
			id, ok := addr.X.(*ast.Ident)
			if !ok {
				return
			}
			obj := p.TypesInfo.ObjectOf(id)
			if _, isStruct := obj.Type().Underlying().(*types.Struct); !isStruct {
				return
			}
			conds := conditions(n)
			if before, seen := filled[obj]; seen && before != conds {
				p.report(n.Args[0], 20, "%s already holds another row, and GORM adds its primary key to the WHERE; read into a new variable", id.Name)
			}
			filled[obj] = conds
		}
	})
}

// conditions is the source of what a query chain filters by: the arguments of its calls, without the destination.
func conditions(call *ast.CallExpr) string {
	var b strings.Builder
	args := call.Args[1:]
	for {
		for _, a := range args {
			b.WriteString(types.ExprString(a))
			b.WriteByte(';')
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return b.String()
		}
		if call, ok = sel.X.(*ast.CallExpr); !ok {
			return b.String()
		}
		args = call.Args
		if inner, ok := call.Fun.(*ast.SelectorExpr); ok && inner.Sel.Name == "WithContext" {
			args = nil
		}
	}
}
