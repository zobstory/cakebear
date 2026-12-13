package backend

import (
	"slices"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Emission for node:http. Each host operation is a call into the runtime's
// http.go, which documents the mapping from the TypeScript API.

// hostGoTypes names the runtime type behind each host type. ir/ names them
// abstractly; this is the one place they become Go.
var hostGoTypes = map[ir.HostType]string{
	ir.HostHTTPServer:      "Server",
	ir.HostIncomingMessage: "IncomingMessage",
	ir.HostServerResponse:  "ServerResponse",
	ir.HostTimeout:         "Timeout",
	ir.HostResponse:        "Response",
	ir.HostHeaders:         "Headers",
	ir.HostURLValue:        "URL",
	ir.HostSearchParams:    "URLSearchParams",
	ir.HostAbortSignal:     "AbortSignal",
}

// hostMethods names the runtime method behind each host operation on a value.
// createServer is the one free function, and is handled separately.
var hostMethods = map[ir.HostOp]string{
	ir.HostListen:    "Listen",
	ir.HostSetHeader: "SetHeader",
	ir.HostWriteHead: "WriteHead",
	ir.HostEnd:       "End",
}

// hostSites is where each host operation that may throw takes the call's
// site among its arguments (runtime/http.go): last, or before listen's
// optional callback.
var hostSites = map[ir.HostOp]int{
	ir.HostListen:    1,
	ir.HostSetHeader: 2,
	ir.HostWriteHead: 1,
}

var hostProps = map[ir.HostProperty]string{
	ir.HostURL:             "URL",
	ir.HostMethod:          "Method",
	ir.HostStatus:          "Status",
	ir.HostOK:              "OK",
	ir.HostStatusText:      "StatusText",
	ir.HostResponseURL:     "URL",
	ir.HostRedirected:      "Redirected",
	ir.HostResponseHeaders: "Headers",
	ir.HostBodyUsed:        "BodyUsed",
	ir.HostResponseType:    "Type",
}

func goHostType(h ir.HostType) (string, bool) {
	if name, ok := hostGoTypes[h]; ok {
		return "*" + rtPkg + "." + name, true
	}
	return "", false
}

// typ spells a type for a declaration, noting when that needs the runtime: a
// host type, a promise, any function type (which takes a *Domain), an
// object (whose struct holds a *Layout), an array or a maybe is a reference
// to the runtime package even in code that never calls it, and Go rejects
// the import's absence as surely as an unused one.
//
// A type with no Go spelling is reported at at, the declaration or
// expression that needs it.
func (e *emitter) typ(t ir.Type, at ir.Span) string {
	if mentionsRuntime(t) {
		e.usesRuntime = true
	}
	e.noteShapes(t, at)
	s, ok := goType(t)
	if !ok {
		return e.cannot(at, "the backend cannot emit a value of type "+t.String()+" yet")
	}
	return s
}

func mentionsRuntime(t ir.Type) bool {
	switch t.Kind {
	case ir.KindHost, ir.KindFunc, ir.KindPromise, ir.KindObject, ir.KindArray, ir.KindMaybe, ir.KindDict, ir.KindUnion:
		return true
	}
	return false
}

func (e *emitter) hostCall(x *ir.HostCall) string {
	if x.Op.IsTimer() {
		return e.timerCall(x)
	}
	if x.Op == ir.HostSpawn {
		return e.spawnCall(x)
	}
	if out, ok := e.fetchCall(x); ok { // emit_fetch.go
		return out
	}
	if out, ok := e.promiseCall(x); ok { // emit_promise.go
		return out
	}
	if out, ok := e.urlCall(x); ok { // emit_url.go
		return out
	}
	args := make([]string, len(x.Args))
	for i, a := range x.Args {
		args[i] = e.expr(a)
	}
	if at, ok := hostSites[x.Op]; ok && at <= len(args) {
		args = slices.Insert(args, at, e.siteArg(x.Span))
	}
	list := strings.Join(args, ", ")

	if x.Op == ir.HostCreateServer {
		e.usesRuntime, e.needsRun = true, true
		return rtPkg + ".CreateServer(" + list + ")"
	}
	method, ok := hostMethods[x.Op]
	if !ok || x.Recv == nil {
		e.unsupported = append(e.unsupported, Unsupported{Span: x.Span, What: describeUnsupported(x)})
		return "#error unhandled host operation"
	}
	e.usesRuntime, e.needsRun = true, true
	return e.receiver(x.Recv, reading(member(x.Op.String()), x.Span)) + "." + method + "(" + list + ")"
}

func (e *emitter) hostProp(x *ir.HostProp) string {
	method, ok := hostProps[x.Prop]
	if !ok {
		method, ok = urlProps[x.Prop] // emit_url.go
	}
	if !ok {
		e.unsupported = append(e.unsupported, Unsupported{Span: x.Span, What: describeUnsupported(x)})
		return "#error unhandled host property"
	}
	return e.receiver(x.Recv, reading(member(x.Prop.String()), x.Span)) + "." + method + "()"
}

// member is the property a host operation reads of its receiver: `end`, of
// ServerResponse.end.
func member(op string) string { return op[strings.LastIndex(op, ".")+1:] }
