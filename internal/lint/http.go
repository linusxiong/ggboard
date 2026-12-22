package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

var ginBind = rule("ginbind",
	"request bodies are decoded with httpx.Bind, never by a gin method that picks the format from the Content-Type",
	func(p *pass) {
		for _, call := range p.calls {
			fn := p.callee(call)
			format := isMethod(fn, pkgGin, "Context",
				"Bind", "BindWith", "MustBindWith", "ShouldBind", "ShouldBindWith", "ShouldBindBodyWith",
				"BindXML", "BindYAML", "BindTOML", "BindPlain",
				"ShouldBindXML", "ShouldBindYAML", "ShouldBindTOML", "ShouldBindPlain",
				"ShouldBindBodyWithXML", "ShouldBindBodyWithYAML", "ShouldBindBodyWithTOML", "ShouldBindBodyWithPlain")
			if format || isFunc(fn, pkgGin+"/binding", "Default") {
				p.report(call, 319, "%s lets the caller choose the decoder: YAML aliases expand without limit and BSON skips validation; use httpx.Bind, or parse the one format the endpoint takes", fn.Name())
			}
		}
	})

var deleteBind = rule("deletebind",
	"a DELETE handler does not read its body with httpx.Bind, which binds the query string for that method",
	func(p *pass) {
		decls := map[types.Object]*ast.FuncDecl{}
		for c := range p.root.Preorder((*ast.FuncDecl)(nil)) {
			decl := c.Node().(*ast.FuncDecl)
			decls[p.TypesInfo.Defs[decl.Name]] = decl
		}
		for _, call := range p.calls {
			fn := p.callee(call)
			if fn == nil || fn.Name() != "DELETE" || fn.Pkg() == nil || fn.Pkg().Path() != pkgGin {
				continue
			}
			for _, arg := range call.Args {
				// A handler is a literal, a function of this package, or what one returns.
				var body ast.Node = arg
				id := arg
				if made, ok := arg.(*ast.CallExpr); ok {
					id = made.Fun
				}
				switch f := id.(type) {
				case *ast.Ident:
					if decl := decls[p.TypesInfo.Uses[f]]; decl != nil {
						body = decl
					}
				case *ast.SelectorExpr:
					if decl := decls[p.TypesInfo.Uses[f.Sel]]; decl != nil {
						body = decl
					}
				}
				ast.Inspect(body, func(n ast.Node) bool {
					if bind, ok := n.(*ast.CallExpr); ok && isFunc(p.callee(bind), pkgHTTPX, "Bind") {
						p.report(bind, 44, "httpx.Bind reads the query string for DELETE, so a JSON body is ignored; use httpx.BindQuery for the query or c.ShouldBindJSON for the body")
					}
					return true
				})
			}
		}
	})

var etagCompare = rule("etagcompare",
	"If-None-Match is compared tag by tag with httpx.ETagMatches, not as a string",
	func(p *pass) {
		isHeader := func(e ast.Expr) bool {
			call, ok := p.resolve(e).(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			fn := p.callee(call)
			if !isMethod(fn, pkgGin, "Context", "GetHeader") && !isMethod(fn, "net/http", "Header", "Get") {
				return false
			}
			name, _ := p.constString(call.Args[0])
			return strings.EqualFold(name, "If-None-Match") || strings.EqualFold(name, "If-Match")
		}
		const msg = "an If-None-Match value is a list of tags, and one tag can contain another; use httpx.ETagMatches"
		for c := range p.root.Preorder((*ast.CallExpr)(nil), (*ast.BinaryExpr)(nil)) {
			if p.inTest(c.Node()) { // a fake server may compare the one tag it sent
				continue
			}
			switch n := c.Node().(type) {
			case *ast.CallExpr:
				if isFunc(p.callee(n), "strings", "Contains", "HasPrefix", "HasSuffix", "Index", "EqualFold") && isHeader(n.Args[0]) {
					p.report(n, 115, msg)
				}
			case *ast.BinaryExpr:
				for _, pair := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
					other, isConst := p.constString(pair[1])
					if (n.Op == token.EQL || n.Op == token.NEQ) && isHeader(pair[0]) && (!isConst || other != "") {
						p.report(n, 115, msg)
					}
				}
			}
		}
	})

var portSuffix = regexp.MustCompile(`^:\d+$`)

var hostPort = rule("hostport",
	"an address is joined with net.JoinHostPort, which brackets IPv6",
	func(p *pass) {
		report := func(e ast.Expr) {
			p.report(e, 117, "host and port joined with +: without brackets an IPv6 address does not parse, and gin then sees an empty client IP; use net.JoinHostPort")
		}
		for c := range p.root.Preorder((*ast.BinaryExpr)(nil), (*ast.AssignStmt)(nil)) {
			switch n := c.Node().(type) {
			case *ast.BinaryExpr:
				port, ok := p.constString(n.Y)
				if n.Op == token.ADD && ok && portSuffix.MatchString(port) && p.TypesInfo.Types[n.X].Value == nil {
					report(n)
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "RemoteAddr" || i >= len(n.Rhs) {
						continue
					}
					sum, ok := ast.Unparen(n.Rhs[i]).(*ast.BinaryExpr)
					if !ok || p.TypesInfo.Types[sum].Value != nil {
						continue
					}
					if port, ok := p.constString(sum.Y); !ok || !portSuffix.MatchString(port) { // else reported above
						report(sum)
					}
				}
			}
		}
	})

var logPath = rule("logpath",
	"a request's raw path or URL is not logged: it can carry a subscription token or a webhook secret",
	func(p *pass) {
		for _, call := range p.calls {
			if !isSlog(p.callee(call)) || p.inTest(call) {
				continue
			}
			for _, arg := range call.Args {
				raw := contains(arg, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					return ok && (sel.Sel.Name == "URL" || sel.Sel.Name == "RequestURI") && isNamed(p.TypesInfo.TypeOf(sel.X), "net/http", "Request")
				})
				if raw {
					p.report(arg, 62, "the raw request path goes into the log, and paths carry tokens; log httpx.LogPath(c), the route pattern")
				}
			}
		}
	})

var serveMemory = rule("servememory",
	"a body in memory is not served with http.ServeContent, which copies it through a buffer of its size",
	func(p *pass) {
		for _, call := range p.calls {
			if p.inTest(call) || !isFunc(p.callee(call), "net/http", "ServeContent") {
				continue
			}
			t := p.TypesInfo.TypeOf(call.Args[len(call.Args)-1])
			if isNamed(t, "bytes", "Reader") || isNamed(t, "strings", "Reader") {
				p.report(call, 354, "http.ServeContent allocates a second buffer for a body that is already in memory; write it directly and keep ServeContent for ranges and conditions")
			}
		}
	})

var unusedError = rule("unusederror",
	"the *httpx.Error a call returns is used",
	func(p *pass) {
		for c := range p.root.Preorder((*ast.ExprStmt)(nil)) {
			call, ok := c.Node().(*ast.ExprStmt).X.(*ast.CallExpr)
			if ok && isNamed(p.TypesInfo.TypeOf(call), pkgHTTPX, "Error") {
				p.report(call, 50, "the returned *httpx.Error is dropped; collect the fields first and build the error once, or return it")
			}
		}
	})
