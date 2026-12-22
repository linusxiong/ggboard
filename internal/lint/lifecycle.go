package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

var detachedCtx = rule("detachedctx",
	"work that outlives its caller keeps the caller's context values (context.WithoutCancel)",
	func(p *pass) {
		for c, call := range p.calls {
			if p.inTest(call) || !isFunc(p.callee(call), "context", "Background", "TODO") {
				continue
			}
			for f := range c.Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
				var params *ast.FieldList
				switch f := f.Node().(type) {
				case *ast.FuncDecl:
					params = f.Type.Params
				case *ast.FuncLit:
					params = f.Type.Params
				}
				if name := p.contextParam(params); name != "" {
					p.report(call, 39, "%s is in scope: pass it on, or context.WithoutCancel of it (with a comment) for work that outlives the caller", name)
					break
				}
			}
		}
	})

// contextParam returns the name of a parameter that is or carries a context.
func (p *pass) contextParam(params *ast.FieldList) string {
	for _, field := range params.List {
		t := p.TypesInfo.TypeOf(field.Type)
		if !isNamed(t, "context", "Context") && !isNamed(t, pkgGin, "Context") && !isNamed(t, "net/http", "Request") {
			continue
		}
		for _, name := range field.Names {
			if name.Name != "_" {
				return name.Name
			}
		}
	}
	return ""
}

var bulkQueue = rule("bulkqueue",
	"a loop that queues mail or notifications waits for room or handles a full queue",
	func(p *pass) {
		for c, call := range p.calls {
			fn := p.callee(call)
			mail := isMethod(fn, pkgMail, "Queue", "Enqueue", "SendTemplate")
			if p.inTest(call) || !mail && !isFunc(fn, pkgNotify, "Emit", "TryEmit") {
				continue
			}
			for loop := range c.Enclosing((*ast.ForStmt)(nil), (*ast.RangeStmt)(nil), (*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
				var body *ast.BlockStmt
				switch n := loop.Node().(type) {
				case *ast.ForStmt:
					body = n.Body
				case *ast.RangeStmt:
					body = n.Body
				}
				full := body != nil && contains(body, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					return ok && id.Name == "ErrQueueFull"
				})
				if body != nil && !full {
					p.report(call, 40, "%s does not wait: past the queue's capacity the rest of the loop is lost; use maintenance.Enqueue or notify.EmitWait, or handle ErrQueueFull", fn.Name())
				}
				break // the innermost loop, or none in this function
			}
		}
	})

var lateRelease = rule("laterelease",
	"an atomic flag is cleared before the result is sent, not in a defer after it",
	func(p *pass) {
		for c := range p.root.Preorder((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
			var body *ast.BlockStmt
			switch f := c.Node().(type) {
			case *ast.FuncDecl:
				body = f.Body
			case *ast.FuncLit:
				body = f.Body
			}
			if body == nil {
				continue
			}
			var release []*ast.DeferStmt
			sends := false
			ownNodes(body, func(n ast.Node) {
				switch n := n.(type) {
				case *ast.DeferStmt:
					if fn := p.callee(n.Call); fn != nil && fn.Name() == "Store" && fn.Pkg() != nil && fn.Pkg().Path() == "sync/atomic" {
						release = append(release, n)
					}
				case *ast.SendStmt:
					sends = true
				}
			})
			for _, d := range release {
				if sends {
					p.report(d, 239, "the deferred Store runs after the send, so the receiver still sees the old state; settle it before sending")
				}
			}
		}
	})

var pointerKey = rule("pointerkey",
	"an address is not used as a key or an identity",
	func(p *pass) {
		for _, call := range p.calls {
			if p.inTest(call) {
				continue
			}
			fn := p.callee(call)
			addr := isMethod(fn, "reflect", "Value", "Pointer", "UnsafePointer", "UnsafeAddr")
			if isFunc(fn, "fmt", "Sprintf", "Appendf") {
				for _, arg := range call.Args {
					format, _ := p.constString(arg)
					addr = addr || strings.Contains(format, "%p")
				}
			}
			if addr {
				p.report(call, 63, "an address can be reused once its object is collected; key by content or version, or make sure the entry keeps the object alive")
			}
		}
	})

var timeEqual = rule("timeequal",
	"two time.Time values are compared with Equal",
	func(p *pass) {
		for c := range p.root.Preorder((*ast.BinaryExpr)(nil)) {
			n := c.Node().(*ast.BinaryExpr)
			if n.Op != token.EQL && n.Op != token.NEQ {
				continue
			}
			if x := p.TypesInfo.TypeOf(n.X); isNamed(x, "time", "Time") && !isPointer(x) && !isPointer(p.TypesInfo.TypeOf(n.Y)) {
				p.report(n, 227, "%s compares the location and the monotonic reading too, and drivers return different locations; use Equal or IsZero", n.Op)
			}
		}
	})

func isPointer(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.Pointer)
	return ok
}

var nilResult = rule("nilresult",
	"the error of a call that returns a pointer is checked before the pointer is used",
	func(p *pass) {
		errType := types.Universe.Lookup("error").Type()
		for c := range p.root.Preorder((*ast.AssignStmt)(nil)) {
			n := c.Node().(*ast.AssignStmt)
			if len(n.Rhs) != 1 || len(n.Lhs) != 2 {
				continue
			}
			call, ok := n.Rhs[0].(*ast.CallExpr)
			if !ok {
				continue
			}
			results, ok := p.TypesInfo.TypeOf(call).(*types.Tuple)
			if !ok || results.Len() != 2 || !types.Identical(results.At(1).Type(), errType) || !isPointer(results.At(0).Type()) {
				continue
			}
			value, _ := n.Lhs[0].(*ast.Ident)
			dropped, _ := n.Lhs[1].(*ast.Ident)
			if dropped != nil && dropped.Name == "_" && (value == nil || value.Name != "_") {
				p.report(n, 171, "when %s fails its result is nil and the next line panics instead of saying why; check the error", types.ExprString(call.Fun))
			}
		}
	})
