// Package gen renders the TypeScript HTTP client file from the IR.
//
// Every method is generated explicitly: the URL is assembled from literals and
// interpolated path variables, query parameters are appended to a URLSearchParams,
// and the body is picked out of the request. Nothing is left to a transport's
// default parameter serialization, because that serialization is not what
// grpc-gateway parses.
package gen

import (
	"fmt"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ir"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ts"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/typeref"
)

// ClientGenerator renders one HTTP client file.
type ClientGenerator struct {
	contract *contract.Options
	opts     *Options

	file   *ts.File
	render *typeref.Renderer

	// needsEncodePathSegments is set when a multi-segment path variable is emitted.
	needsEncodePathSegments bool
	// wroteMethod reports that at least one callable method was emitted, so the
	// runtime import is used.
	wroteMethod bool
}

// NewClient starts a client generator.
func NewClient(c *contract.Options, opts *Options) *ClientGenerator {
	return &ClientGenerator{contract: c, opts: opts}
}

// Generate renders the client file for one proto file. It returns "" when the
// file declares no service at all.
func (g *ClientGenerator) Generate(f *ir.File) (string, error) {
	g.needsEncodePathSegments = false
	g.wroteMethod = false

	scratch := ts.NewFile("")
	g.file = scratch
	// No local-name table: every message reference, including one from this same
	// proto, goes through the types file's namespace import. That is what a client
	// file wants, since its only declarations are the service shapes.
	g.render = typeref.New(g.contract, g.file, f.ProtoPath, nil)

	g.writeBody(f)

	body := scratch.Body()
	if strings.TrimSpace(body) == "" {
		return "", nil
	}

	final := ts.NewFile(contract.Header(pluginName, f.ProtoPath))
	for _, imp := range scratch.Imports() {
		final.AddNamespaceImport(imp.Module, imp.Alias)
	}
	if g.wroteMethod {
		writeTransportTypes(final)
		final.P("")
	}

	if g.needsEncodePathSegments {
		final.PVerbatim(encodePathSegmentsHelper)
		final.P("")
	}
	if g.render.WritesJSONAlias() {
		writeJSONAlias(final)
		final.P("")
	}
	final.PVerbatim(body)
	return final.WriteString(), nil
}

// writeTransportTypes emits the fixed transport contract into a client file.
//
// The three declarations are repeated in every .pb.gw.ts rather than imported
// from a shared runtime module: each generated file is then self-contained, and
// an application can implement Request once and pass it to any factory. The
// shapes are structural, so the copies are interchangeable.
func writeTransportTypes(f *ts.File) {
	f.P("/** One HTTP request as the generated clients hand it to the transport. */")
	f.P("export interface RequestOptions {")
	f.Indent(func() {
		f.P("/** Path and query string, relative to the transport's base URL. */")
		f.P("url: string;")
		f.P("/** HTTP method, upper case. */")
		f.P("method: string;")
		f.P("/** Request body as a plain object using protojson field names. */")
		f.P("body?: unknown;")
		f.P("headers?: HeadersInit;")
		f.P("signal?: AbortSignal;")
	})
	f.P("}")
	f.P("")
	f.P("/** Per-call options; url, method and body are filled in by the generated client. */")
	f.P(`export type CallOptions = Omit<RequestOptions, "url" | "method" | "body">;`)
	f.P("")
	f.P("/** The transport the generated clients call. */")
	f.P("export type Request = <T>(options: RequestOptions) => Promise<T>;")
}

// writeJSONAlias emits the recursive JSON helper used when an RPC takes or
// returns google.protobuf.Struct/Value directly.
func writeJSONAlias(f *ts.File) {
	f.P("type JsonValue =")
	f.Indent(func() {
		f.P("| null")
		f.P("| boolean")
		f.P("| number")
		f.P("| string")
		f.P("| JsonValue[]")
		f.P("| { [key: string]: JsonValue };")
	})
}

// writeBody renders every service of the file.
func (g *ClientGenerator) writeBody(f *ir.File) {
	wrote := false
	for _, svc := range f.Services {
		if wrote {
			g.file.P("")
		}
		g.writeService(svc)
		wrote = true
	}
}

// encodePathSegmentsHelper encodes a multi-segment path variable segment by
// segment.
//
// A variable such as {name=shippers/*} carries slashes in its value, and the
// gateway matches those slashes as path separators. Encoding the whole value as
// one token turns `shippers/123` into `shippers%2F123`, which no longer matches
// the route. The helper is inlined per file rather than shared, so every
// generated file is self-contained and Bazel actions stay independent.
const encodePathSegmentsHelper = `const encodePathSegments = (value: unknown): string =>
  String(value)
    .split("/")
    .map(encodeURIComponent)
    .join("/");`

// writeService renders one service.
func (g *ClientGenerator) writeService(svc *ir.Service) {
	if g.opts.ClientStyle == "none" {
		return
	}

	generated := generatedBindings(svc)
	if len(generated) == 0 {
		if doc := g.doc(svc.Comment, 0); doc != "" {
			g.file.PVerbatim(doc)
		}
		g.file.P("// %s has no generated methods.", svc.Name)
		g.writeSkipComments(svc)
		return
	}

	g.writeSkipComments(svc)

	switch g.opts.ClientStyle {
	case "functions":
		g.writeFunctionService(generated)
	default:
		g.writeFactoryService(svc, generated)
	}
}

type methodBinding struct {
	method  *ir.Method
	binding *ir.Binding
}

func generatedBindings(svc *ir.Service) []methodBinding {
	var out []methodBinding
	for _, m := range svc.Methods {
		for _, b := range m.Bindings {
			out = append(out, methodBinding{method: m, binding: b})
		}
	}
	return out
}

func (g *ClientGenerator) writeSkipComments(svc *ir.Service) {
	for _, m := range svc.Methods {
		if m.SkipReason == "" {
			continue
		}
		g.file.P("// %s not generated: %s", m.Name, m.SkipReason)
	}
}

// writeFactoryService renders an interface plus a factory returning an object
// literal. The factory is the default shape: it keeps the injected transport out
// of every call site and still produces tree-shakeable methods.
func (g *ClientGenerator) writeFactoryService(svc *ir.Service, methods []methodBinding) {
	g.wroteMethod = true

	if doc := g.doc(svc.Comment, 0); doc != "" {
		g.file.PVerbatim(doc)
	}
	g.file.P("export interface %s {", svc.ClientName)
	g.file.Indent(func() {
		for _, mb := range methods {
			if doc := g.doc(mb.method.Comment, g.file.Depth()); doc != "" {
				g.file.PVerbatim(doc)
			}
			g.file.P("%s(request: %s, options?: CallOptions): Promise<%s>;",
				mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
		}
	})
	g.file.P("}")
	g.file.P("")
	g.file.P("export function %s(send: Request): %s {", svc.FactoryName, svc.ClientName)
	g.file.Indent(func() {
		g.file.P("return {")
		g.file.Indent(func() {
			for _, mb := range methods {
				if doc := g.doc(mb.method.Comment, g.file.Depth()); doc != "" {
					g.file.PVerbatim(doc)
				}
				g.file.P("async %s(request: %s, options?: CallOptions): Promise<%s> {",
					mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
				g.file.Indent(func() {
					g.writeStatements(mb.binding, g.outputType(mb.method, mb.binding))
				})
				g.file.P("},")
			}
		})
		g.file.P("};")
	})
	g.file.P("}")
}

// writeFunctionService renders one exported function per binding. The transport
// is the first parameter, since there is no factory to receive it.
func (g *ClientGenerator) writeFunctionService(methods []methodBinding) {
	g.wroteMethod = true

	for i, mb := range methods {
		if i > 0 {
			g.file.P("")
		}
		if doc := g.doc(mb.method.Comment, 0); doc != "" {
			g.file.PVerbatim(doc)
		}
		g.file.P("export async function %s(send: Request, request: %s, options?: CallOptions): Promise<%s> {",
			mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
		g.file.Indent(func() {
			g.writeStatements(mb.binding, g.outputType(mb.method, mb.binding))
		})
		g.file.P("}")
	}
}

// doc renders a JSDoc block at depth, unless emit_comments=false.
func (g *ClientGenerator) doc(text string, depth int) string {
	if !g.opts.EmitComment {
		return ""
	}
	return ts.JSDoc(text, strings.Repeat("  ", depth))
}

// inputType renders the request message type, inlining a well-known type when the
// RPC takes one directly.
func (g *ClientGenerator) inputType(m *ir.Method) string {
	return g.messageType(m.Input)
}

// outputType renders the response type. response_body makes the gateway marshal
// only that field, so the HTTP body is the field value, never the wrapper.
func (g *ClientGenerator) outputType(m *ir.Method, b *ir.Binding) string {
	if b.ResponseBodyAccess != nil {
		return g.render.Type(b.ResponseBodyAccess.Type, b.ResponseBodyAccess.Repeated)
	}
	return g.messageType(m.Output)
}

func (g *ClientGenerator) messageType(m *ir.Message) string {
	if m == nil {
		return "unknown"
	}
	return g.render.Base(&ir.Type{Kind: ir.KindMessage, WKT: m.WKT, Message: m})
}

// writeStatements renders the body of one method.
func (g *ClientGenerator) writeStatements(b *ir.Binding, responseType string) {
	// Path variables must be present: a missing one produces a URL such as
	// `/v1/users/undefined`, which the gateway may route to a handler with a
	// literal "undefined" id. A variable with a fixed sub-template carries no
	// request value, so it needs no check.
	var required []*ir.PathVariable
	for _, v := range b.PathVariables {
		if v.Literal == "" {
			required = append(required, v)
		}
	}
	for i, v := range required {
		if i > 0 {
			g.file.P("")
		}
		// Only `== null` is used. A truthiness test would reject 0, false and "",
		// all of which are legitimate values.
		g.file.P("if (%s == null) {", v.Access.String())
		g.file.P("  throw new Error(%s);", ir.Quote("missing required path parameter: "+v.FieldPath.String()))
		g.file.P("}")
	}

	if len(b.QueryFields) > 0 {
		if len(required) > 0 {
			g.file.P("")
		}
		g.writeQuery(b)
	}

	if len(required) > 0 || len(b.QueryFields) > 0 {
		g.file.P("")
	}
	// A route with no path variable, no query field and no body never reads the
	// request. Referencing it keeps the generated file compiling under
	// noUnusedParameters without changing the public signature.
	if len(required) == 0 && len(b.QueryFields) == 0 && !b.BodyAll && b.BodyAccess == nil {
		g.file.P("void request;")
		g.file.P("")
	}
	g.writeRequest(b, responseType)
}

// writeQuery collects query parameters into a URLSearchParams.
//
// URLSearchParams is used rather than a transport's `params` option because it
// applies the encoding the gateway's url.ParseQuery expects, needs no global
// paramsSerializer, and keeps the generated code readable.
func (g *ClientGenerator) writeQuery(b *ir.Binding) {
	g.file.P("const query = new URLSearchParams();")
	for _, qf := range b.QueryFields {
		g.writeQueryField(qf)
	}
	g.file.P("const queryString = query.toString();")
}

// writeQueryField emits the append statements for one leaf field.
func (g *ClientGenerator) writeQueryField(qf *ir.QueryField) {
	key := qf.Key
	access := qf.Access.String()

	switch {
	case qf.IsMap:
		// The bracket form is mandatory: the gateway parses `name[key]=value` and
		// URL-decodes both halves. `name.key=value` would be read as a field path
		// and rejected.
		g.file.P("Object.entries(%s ?? {}).forEach(([key, value]) => {", access)
		g.file.P("  query.append(`%s[${key}]`, %s(value));", key, queryStringify(qf.Leaf.MapValue))
		g.file.P("});")

	case qf.IsRepeated:
		// Repeated values become same-name repeated parameters: ids=1&ids=2.
		g.file.P("(%s ?? []).forEach((value) => {", access)
		g.file.P("  query.append(%s, %s(value));", ir.Quote(key), queryStringify(qf.Leaf))
		g.file.P("});")

	default:
		// Only null and undefined are omitted, so 0, false and "" still reach the
		// gateway.
		g.file.P("if (%s != null) {", access)
		g.file.P("  query.append(%s, %s(%s));", ir.Quote(key), queryStringify(qf.Leaf), access)
		g.file.P("}")
	}
}

// queryStringify picks the conversion for one query value. JSON types are
// objects in TypeScript, and String() would send "[object Object]"; the gateway
// parses those as JSON. Every other leaf is a scalar or a WKT that protojson
// represents as a string.
func queryStringify(t *ir.Type) string {
	if t == nil {
		return "String"
	}
	if t.Kind == ir.KindAny ||
		t.WKT == ir.WKTStruct || t.WKT == ir.WKTValue || t.WKT == ir.WKTListValue {
		return "JSON.stringify"
	}
	return "String"
}

// writeRequest emits the transport call.
func (g *ClientGenerator) writeRequest(b *ir.Binding, responseType string) {
	g.file.P("return send<%s>({", responseType)
	g.file.Indent(func() {
		g.file.P("...options,")
		g.file.P("url: %s,", g.urlExpression(b))
		g.file.P("method: %s,", ir.Quote(b.HTTPMethod))
		switch {
		case b.BodyAll:
			g.file.P("body: request,")
		case b.BodyAccess != nil:
			g.file.P("body: %s,", b.BodyAccess.String())
		}
	})
	g.file.P("});")
}

// urlExpression renders the URL assembly, including query string appending.
func (g *ClientGenerator) urlExpression(b *ir.Binding) string {
	var literal strings.Builder
	literal.WriteString("`")
	if len(b.Template.Segments) == 0 {
		// The root template "/" has no segments and would otherwise render as "".
		literal.WriteString("/")
	}
	for _, seg := range b.Template.Segments {
		literal.WriteString("/")
		if seg.Variable == nil {
			literal.WriteString(escapeTemplate(seg.Literal))
			continue
		}
		var pv *ir.PathVariable
		for _, v := range b.PathVariables {
			if v.FieldPath.String() == seg.Variable.FieldPath.String() {
				pv = v
				break
			}
		}
		if pv == nil {
			// Unreachable: PathVariables is built from these same template
			// variables. Failing loudly beats emitting a silently wrong URL.
			panic("unresolved path variable: " + seg.Variable.FieldPath.String())
		}
		if pv.Literal != "" {
			// {name=shippers} names a fixed URL segment: sending the request value
			// would produce a path the gateway does not match.
			literal.WriteString(escapeTemplate(pv.Literal))
			continue
		}
		literal.WriteString("${")
		if seg.Variable.MultiSeg {
			// A multi-segment value keeps its slashes literal.
			g.needsEncodePathSegments = true
			literal.WriteString("encodePathSegments(")
			literal.WriteString(pv.Access.String())
			literal.WriteString(")")
		} else {
			literal.WriteString("encodeURIComponent(String(")
			literal.WriteString(pv.Access.String())
			literal.WriteString("))")
		}
		literal.WriteString("}")
	}
	if b.Template.Verb != "" {
		// The verb is part of the registered route, so it stays outside the
		// variable and outside the encoding.
		literal.WriteString(":")
		literal.WriteString(escapeTemplate(b.Template.Verb))
	}
	literal.WriteString("`")

	if len(b.QueryFields) == 0 {
		return literal.String()
	}
	// The separator is only added when there is actually a query string, so a call
	// with no parameters produces the bare registered path.
	return fmt.Sprintf("%s.concat(queryString === \"\" ? \"\" : `?${queryString}`)", literal.String())
}

// escapeTemplate escapes backticks and interpolation markers, so a literal path
// segment cannot break out of the template string.
func escapeTemplate(s string) string {
	s = strings.ReplaceAll(s, "`", "\\`")
	return strings.ReplaceAll(s, "${", "\\${")
}
