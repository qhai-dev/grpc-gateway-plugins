package generator

import (
	"fmt"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
)

// ClientGenerator renders the HTTP client declarations of one proto file.
//
// Every method is generated explicitly: the URL is assembled from literals and
// interpolated path variables, query parameters are appended to a URLSearchParams,
// and the body is picked out of the request. Nothing is left to a transport's
// default parameter serialization, because that serialization is not what
// grpc-gateway parses.
type ClientGenerator struct {
	opts *Options

	// body accumulates the service declarations. It is a separate file from the
	// output so the transport preamble can be written ahead of them once the
	// renderer knows which helpers the services need.
	body   *codegen.File
	render *Renderer

	// needsEncodePathSegments is set when a multi-segment path variable is emitted.
	needsEncodePathSegments bool
	// wroteMethod reports that at least one callable method was emitted, so the
	// transport contract is used.
	wroteMethod bool
}

// NewClient starts a client generator.
func NewClient(opts *Options) *ClientGenerator {
	return &ClientGenerator{opts: opts}
}

// Generate renders the service declarations for one proto file. render is bound
// to the output file, so type references use the local declarations and any
// cross-file import lands in the same file. It returns "" when the file declares
// no service.
func (g *ClientGenerator) Generate(f *model.File, render *Renderer) string {
	g.needsEncodePathSegments = false
	g.wroteMethod = false

	g.body = codegen.NewFile("")
	g.render = render

	g.writeBody(f)

	if strings.TrimSpace(g.body.Body()) == "" {
		return ""
	}
	return g.body.Body()
}

// WroteMethod reports whether a callable method was emitted, meaning the file
// needs the transport naming.
func (g *ClientGenerator) WroteMethod() bool { return g.wroteMethod }

// NeedsEncodePathSegments reports whether a multi-segment path variable was
// emitted, meaning the file needs the helper.
func (g *ClientGenerator) NeedsEncodePathSegments() bool { return g.needsEncodePathSegments }

// WriteTransportTypes emits the fixed transport contract into a generated file.
//
// The three declarations live in every generated .pb.gw.ts rather than in a shared
// runtime module: each file is then self-contained, and an application can
// implement HttpRequest once and pass it to any factory. The shapes are
// structural, so the copies are interchangeable.
//
// The names are prefixed with Http because a proto message is free to be called
// Request, RequestOptions or CallOptions; generate refuses to write the file if
// a declaration would collide (see checkReservedNames).
func WriteTransportTypes(f *codegen.File) {
	f.P("/** One HTTP request as the generated clients hand it to the transport. */")
	f.P("export interface HttpRequestOptions {")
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
	f.P(`export type HttpCallOptions = Omit<HttpRequestOptions, "url" | "method" | "body">;`)
	f.P("")
	f.P("/** The transport the generated clients call. */")
	f.P("export type HttpRequest = <T>(options: HttpRequestOptions) => Promise<T>;")
}

// writeBody renders every service of the file.
func (g *ClientGenerator) writeBody(f *model.File) {
	wrote := false
	for _, svc := range f.Services {
		if wrote {
			g.body.P("")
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
func (g *ClientGenerator) writeService(svc *model.Service) {
	if g.opts.ClientStyle == "none" {
		return
	}

	generated := generatedBindings(svc)
	if len(generated) == 0 {
		if doc := g.doc(svc.Comment, 0); doc != "" {
			g.body.PVerbatim(doc)
		}
		g.body.P("// %s has no generated methods.", svc.Name)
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
	method  *model.Method
	binding *model.Binding
}

func generatedBindings(svc *model.Service) []methodBinding {
	var out []methodBinding
	for _, m := range svc.Methods {
		for _, b := range m.Bindings {
			out = append(out, methodBinding{method: m, binding: b})
		}
	}
	return out
}

func (g *ClientGenerator) writeSkipComments(svc *model.Service) {
	for _, m := range svc.Methods {
		if m.SkipReason == "" {
			continue
		}
		g.body.P("// %s not generated: %s", m.Name, m.SkipReason)
	}
}

// writeFactoryService renders an interface plus a factory returning an object
// literal. The factory is the default shape: it keeps the injected transport out
// of every call site and still produces tree-shakeable methods.
func (g *ClientGenerator) writeFactoryService(svc *model.Service, methods []methodBinding) {
	g.wroteMethod = true

	iface := svc.Name
	if doc := g.doc(svc.Comment, 0); doc != "" {
		g.body.PVerbatim(doc)
	}
	g.body.P("export interface %s {", iface)
	g.body.Indent(func() {
		for _, mb := range methods {
			if doc := g.doc(mb.method.Comment, g.body.Depth()); doc != "" {
				g.body.PVerbatim(doc)
			}
			g.body.P("%s(request: %s, options?: HttpCallOptions): Promise<%s>;",
				mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
		}
	})
	g.body.P("}")
	g.body.P("")
	g.body.P("export function %s(send: HttpRequest): %s {", svc.FactoryName, iface)
	g.body.Indent(func() {
		g.body.P("return {")
		g.body.Indent(func() {
			for _, mb := range methods {
				if doc := g.doc(mb.method.Comment, g.body.Depth()); doc != "" {
					g.body.PVerbatim(doc)
				}
				g.body.P("async %s(request: %s, options?: HttpCallOptions): Promise<%s> {",
					mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
				g.body.Indent(func() {
					g.writeStatements(mb.binding, g.outputType(mb.method, mb.binding))
				})
				g.body.P("},")
			}
		})
		g.body.P("};")
	})
	g.body.P("}")
}

// writeFunctionService renders one exported function per binding. The transport
// is the first parameter, since there is no factory to receive it.
func (g *ClientGenerator) writeFunctionService(methods []methodBinding) {
	g.wroteMethod = true

	for i, mb := range methods {
		if i > 0 {
			g.body.P("")
		}
		if doc := g.doc(mb.method.Comment, 0); doc != "" {
			g.body.PVerbatim(doc)
		}
		g.body.P("export async function %s(send: HttpRequest, request: %s, options?: HttpCallOptions): Promise<%s> {",
			mb.binding.ClientName, g.inputType(mb.method), g.outputType(mb.method, mb.binding))
		g.body.Indent(func() {
			g.writeStatements(mb.binding, g.outputType(mb.method, mb.binding))
		})
		g.body.P("}")
	}
}

// doc renders a JSDoc block at depth, unless emit_comments=false.
func (g *ClientGenerator) doc(text string, depth int) string {
	if !g.opts.EmitComment {
		return ""
	}
	return codegen.JSDoc(text, strings.Repeat("  ", depth))
}

// inputType renders the request message type, inlining a well-known type when the
// RPC takes one directly.
func (g *ClientGenerator) inputType(m *model.Method) string {
	return g.messageType(m.Input)
}

// outputType renders the response type. response_body makes the gateway marshal
// only that field, so the HTTP body is the field value, never the wrapper.
func (g *ClientGenerator) outputType(m *model.Method, b *model.Binding) string {
	if b.ResponseBodyAccess != nil {
		return g.render.Type(b.ResponseBodyAccess.Type, b.ResponseBodyAccess.Repeated)
	}
	return g.messageType(m.Output)
}

func (g *ClientGenerator) messageType(m *model.Message) string {
	if m == nil {
		return "unknown"
	}
	return g.render.Base(&model.Type{Kind: model.KindMessage, WKT: m.WKT, Message: m})
}

// writeStatements renders the body of one method.
func (g *ClientGenerator) writeStatements(b *model.Binding, responseType string) {
	// Path variables must be present: a missing one produces a URL such as
	// `/v1/users/undefined`, which the gateway may route to a handler with a
	// literal "undefined" id. A variable with a fixed sub-template carries no
	// request value, so it needs no check.
	var required []*model.PathVariable
	for _, v := range b.PathVariables {
		if v.Literal == "" {
			required = append(required, v)
		}
	}
	for i, v := range required {
		if i > 0 {
			g.body.P("")
		}
		// Only `== null` is used. A truthiness test would reject 0, false and "",
		// all of which are legitimate values.
		g.body.P("if (%s == null) {", v.Access.String())
		g.body.P("  throw new Error(%s);", model.Quote("missing required path parameter: "+v.FieldPath.String()))
		g.body.P("}")
	}

	if len(b.QueryFields) > 0 {
		if len(required) > 0 {
			g.body.P("")
		}
		g.writeQuery(b)
	}

	if len(required) > 0 || len(b.QueryFields) > 0 {
		g.body.P("")
	}
	// A route with no path variable, no query field and no body never reads the
	// request. Referencing it keeps the generated file compiling under
	// noUnusedParameters without changing the public signature.
	if len(required) == 0 && len(b.QueryFields) == 0 && !b.BodyAll && b.BodyAccess == nil {
		g.body.P("void request;")
		g.body.P("")
	}
	g.writeRequest(b, responseType)
}

// writeQuery collects query parameters into a URLSearchParams.
//
// URLSearchParams is used rather than a transport's `params` option because it
// applies the encoding the gateway's url.ParseQuery expects, needs no global
// paramsSerializer, and keeps the generated code readable.
func (g *ClientGenerator) writeQuery(b *model.Binding) {
	g.body.P("const query = new URLSearchParams();")
	for _, qf := range b.QueryFields {
		g.writeQueryField(qf)
	}
	g.body.P("const queryString = query.toString();")
}

// writeQueryField emits the append statements for one leaf field.
func (g *ClientGenerator) writeQueryField(qf *model.QueryField) {
	key := qf.Key
	access := qf.Access.String()

	switch {
	case qf.IsMap:
		// The bracket form is mandatory: the gateway parses `name[key]=value` and
		// URL-decodes both halves. `name.key=value` would be read as a field path
		// and rejected.
		g.body.P("Object.entries(%s ?? {}).forEach(([key, value]) => {", access)
		g.body.P("  query.append(`%s[${key}]`, %s(value));", key, queryStringify(qf.Leaf.MapValue))
		g.body.P("});")

	case qf.IsRepeated:
		// Repeated values become same-name repeated parameters: ids=1&ids=2.
		g.body.P("(%s ?? []).forEach((value) => {", access)
		g.body.P("  query.append(%s, %s(value));", model.Quote(key), queryStringify(qf.Leaf))
		g.body.P("});")

	default:
		// Only null and undefined are omitted, so 0, false and "" still reach the
		// gateway.
		g.body.P("if (%s != null) {", access)
		g.body.P("  query.append(%s, %s(%s));", model.Quote(key), queryStringify(qf.Leaf), access)
		g.body.P("}")
	}
}

// queryStringify picks the conversion for one query value. JSON types are
// objects in TypeScript, and String() would send "[object Object]"; the gateway
// parses those as JSON. Every other leaf is a scalar or a WKT that protojson
// represents as a string.
func queryStringify(t *model.Type) string {
	if t == nil {
		return "String"
	}
	if t.Kind == model.KindAny ||
		t.WKT == model.WKTStruct || t.WKT == model.WKTValue || t.WKT == model.WKTListValue {
		return "JSON.stringify"
	}
	return "String"
}

// writeRequest emits the transport call.
func (g *ClientGenerator) writeRequest(b *model.Binding, responseType string) {
	g.body.P("return send<%s>({", responseType)
	g.body.Indent(func() {
		g.body.P("...options,")
		g.body.P("url: %s,", g.urlExpression(b))
		g.body.P("method: %s,", model.Quote(b.HTTPMethod))
		switch {
		case b.BodyAll:
			g.body.P("body: request,")
		case b.BodyAccess != nil:
			g.body.P("body: %s,", b.BodyAccess.String())
		}
	})
	g.body.P("});")
}

// urlExpression renders the URL assembly, including query string appending.
func (g *ClientGenerator) urlExpression(b *model.Binding) string {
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
		var pv *model.PathVariable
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
