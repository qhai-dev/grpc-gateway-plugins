package generator

import (
	"fmt"
	"strings"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plan"
)

// ClientGenerator renders the HTTP client declarations of one proto file.
//
// Every method is generated explicitly: the URL is assembled from literals and
// interpolated path variables, query parameters are appended to a URLSearchParams,
// and the body is picked out of the request. Nothing is left to a transport's
// default parameter serialization, because that serialization is not what
// grpc-gateway parses.
type ClientGenerator struct {
	cfg *config.Options

	// body accumulates the service declarations. The plan already decided which
	// helpers the file needs, so the pipeline writes them around this body.
	body   *codegen.File
	render *Renderer
}

// NewClient starts a client generator.
func NewClient(cfg *config.Options) *ClientGenerator {
	return &ClientGenerator{cfg: cfg}
}

// Generate renders the service declarations for one proto file. render is bound
// to the output file, so type references use the local declarations and any
// cross-file import lands in the same file. It returns "" when the file declares
// no service.
func (g *ClientGenerator) Generate(fp *plan.FilePlan, render *Renderer) string {
	g.body = codegen.NewFile("")
	g.render = render

	g.writeBody(fp)

	if strings.TrimSpace(g.body.Body()) == "" {
		return ""
	}
	return g.body.Body()
}

// writeBody renders every service of the file.
func (g *ClientGenerator) writeBody(fp *plan.FilePlan) {
	wrote := false
	for _, svc := range fp.Services {
		if wrote {
			g.body.P("")
		}
		g.writeService(svc)
		wrote = true
	}
}

// writeService renders one service.
func (g *ClientGenerator) writeService(svc *plan.ServicePlan) {
	if g.cfg.ClientStyle == "none" {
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

	switch g.cfg.ClientStyle {
	case "functions":
		g.writeFunctionService(generated)
	default:
		g.writeFactoryService(svc, generated)
	}
}

type methodBinding struct {
	method  *plan.MethodPlan
	binding *plan.BindingPlan
}

func generatedBindings(svc *plan.ServicePlan) []methodBinding {
	var out []methodBinding
	for _, m := range svc.Methods {
		for _, b := range m.Bindings {
			out = append(out, methodBinding{method: m, binding: b})
		}
	}
	return out
}

func (g *ClientGenerator) writeSkipComments(svc *plan.ServicePlan) {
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
func (g *ClientGenerator) writeFactoryService(svc *plan.ServicePlan, methods []methodBinding) {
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
	if !g.cfg.EmitComment {
		return ""
	}
	return codegen.JSDoc(text, strings.Repeat("  ", depth))
}

// inputType renders the request message type, inlining a well-known type when the
// RPC takes one directly.
func (g *ClientGenerator) inputType(m *plan.MethodPlan) string {
	return g.messageType(m.Input)
}

// outputType renders the response type. response_body makes the gateway marshal
// only that field, so the HTTP body is the field value, never the wrapper.
func (g *ClientGenerator) outputType(m *plan.MethodPlan, b *plan.BindingPlan) string {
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
func (g *ClientGenerator) writeStatements(b *plan.BindingPlan, responseType string) {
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
		g.body.P("if (%s == null) {", codegen.AccessChain("request", v.Access.Hops))
		g.body.P("  throw new Error(%s);", codegen.Quote("missing required path parameter: "+v.FieldPath.String()))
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
func (g *ClientGenerator) writeQuery(b *plan.BindingPlan) {
	g.body.P("const query = new URLSearchParams();")
	for _, qf := range b.QueryFields {
		g.writeQueryField(qf)
	}
	g.body.P("const queryString = query.toString();")
}

// writeQueryField emits the append statements for one leaf field.
func (g *ClientGenerator) writeQueryField(qf *plan.QueryFieldPlan) {
	key := qf.Key
	access := codegen.AccessChain("request", qf.Access.Hops)
	encode := codegen.QueryEncoder(qf.Encode)

	switch {
	case qf.IsMap:
		// The bracket form is mandatory: the gateway parses `name[key]=value` and
		// URL-decodes both halves. `name.key=value` would be read as a field path
		// and rejected.
		g.body.P("Object.entries(%s ?? {}).forEach(([key, value]) => {", access)
		g.body.P("  query.append(`%s[${key}]`, %s(value));", key, encode)
		g.body.P("});")

	case qf.IsRepeated:
		// Repeated values become same-name repeated parameters: ids=1&ids=2.
		g.body.P("(%s ?? []).forEach((value) => {", access)
		g.body.P("  query.append(%s, %s(value));", codegen.Quote(key), encode)
		g.body.P("});")

	default:
		// Only null and undefined are omitted, so 0, false and "" still reach the
		// gateway.
		g.body.P("if (%s != null) {", access)
		g.body.P("  query.append(%s, %s(%s));", codegen.Quote(key), encode, access)
		g.body.P("}")
	}
}

// writeRequest emits the transport call.
func (g *ClientGenerator) writeRequest(b *plan.BindingPlan, responseType string) {
	g.body.P("return send<%s>({", responseType)
	g.body.Indent(func() {
		g.body.P("...options,")
		g.body.P("url: %s,", g.urlExpression(b))
		g.body.P("method: %s,", codegen.Quote(b.HTTPMethod))
		switch {
		case b.BodyAll:
			g.body.P("body: request,")
		case b.BodyAccess != nil:
			g.body.P("body: %s,", codegen.AccessChain("request", b.BodyAccess.Hops))
		}
	})
	g.body.P("});")
}

// urlExpression renders the URL assembly, including query string appending.
func (g *ClientGenerator) urlExpression(b *plan.BindingPlan) string {
	var literal strings.Builder
	literal.WriteString("`")
	if len(b.Segments) == 0 {
		// The root template "/" has no segments and would otherwise render as "".
		literal.WriteString("/")
	}
	for _, seg := range b.Segments {
		literal.WriteString("/")
		if seg.Variable == nil {
			literal.WriteString(escapeTemplate(seg.Literal))
			continue
		}
		pv := seg.Variable
		if pv.Literal != "" {
			// {name=shippers} names a fixed URL segment: sending the request value
			// would produce a path the gateway does not match.
			literal.WriteString(escapeTemplate(pv.Literal))
			continue
		}
		literal.WriteString("${")
		if pv.MultiSeg {
			// A multi-segment value keeps its slashes literal.
			literal.WriteString(codegen.HelperSpecFor(codegen.HelperEncodePathSegments).Name + "(")
			literal.WriteString(codegen.AccessChain("request", pv.Access.Hops))
			literal.WriteString(")")
		} else {
			literal.WriteString("encodeURIComponent(String(")
			literal.WriteString(codegen.AccessChain("request", pv.Access.Hops))
			literal.WriteString("))")
		}
		literal.WriteString("}")
	}
	if b.Verb != "" {
		// The verb is part of the registered route, so it stays outside the
		// variable and outside the encoding.
		literal.WriteString(":")
		literal.WriteString(escapeTemplate(b.Verb))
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
