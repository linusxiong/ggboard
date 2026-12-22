package lint

import (
	"go/ast"
	"go/types"
	"strings"
)

// isSlog reports whether fn writes a log record or builds an attribute for one.
func isSlog(fn *types.Func) bool {
	levels := []string{"Debug", "Info", "Warn", "Error", "DebugContext", "InfoContext", "WarnContext", "ErrorContext", "Log", "LogAttrs", "With"}
	return isMethod(fn, "log/slog", "Logger", levels...) || isFunc(fn, "log/slog", append(levels, "Any", "String", "Group")...)
}

var slogPointer = rule("slogpointer",
	"a pointer to a plain value is dereferenced before it is logged",
	func(p *pass) {
		for _, call := range p.calls {
			if !isSlog(p.callee(call)) {
				continue
			}
			for _, arg := range call.Args {
				ptr, ok := types.Unalias(p.TypesInfo.TypeOf(arg)).(*types.Pointer)
				if !ok {
					continue
				}
				// A type that formats itself (time.Time, netip.Addr) prints its value through a pointer too.
				if _, basic := ptr.Elem().Underlying().(*types.Basic); basic && !formatsItself(ptr) {
					p.report(arg, 31, "a %s is logged as a memory address; log the value it points to", types.TypeString(ptr, types.RelativeTo(p.Pkg)))
				}
			}
		}
	})

func formatsItself(t types.Type) bool {
	set := types.NewMethodSet(t)
	for _, name := range []string{"LogValue", "MarshalText", "String", "Error"} {
		if set.Lookup(nil, name) != nil {
			return true
		}
	}
	return false
}

// secretFields are the model and config fields that sign somebody in or connect to something.
var secretFields = map[string]bool{
	"apikey": true, "backupcodes": true, "jwtsecret": true, "password": true, "passwordhash": true, "secret": true, "secretkey": true,
	"servertoken": true, "token": true, "totpsecret": true, "uuid": true, "webhooksecret": true,
}

var secretLog = rule("secretlog",
	"a credential field is not written to a log or an error message",
	func(p *pass) {
		for _, call := range p.calls {
			fn := p.callee(call)
			if p.inTest(call) || !isSlog(fn) && !isFunc(fn, "fmt", "Errorf") && !isFunc(fn, "errors", "New") {
				continue
			}
			for _, arg := range call.Args {
				sel, ok := ast.Unparen(arg).(*ast.SelectorExpr)
				if !ok || !secretFields[strings.ToLower(sel.Sel.Name)] {
					continue
				}
				field, ok := p.TypesInfo.Uses[sel.Sel].(*types.Var)
				if ok && field.IsField() {
					p.report(arg, 57, "%s can sign in or connect; log the id of what it belongs to", types.ExprString(sel))
				}
			}
		}
	})
