package generator

import (
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plan"
)

// TypesGenerator renders the message and enum declarations of one proto file
// into the file that will also carry its HTTP client.
type TypesGenerator struct {
	cfg *config.Options

	file   *codegen.File
	render *Renderer
	// local maps every type declared in this file to its TypeScript name, so a
	// field can reference a type declared later without an import.
	local map[protoreflect.FullName]string
}

// NewTypesGenerator starts a types generator.
func NewTypesGenerator(cfg *config.Options) *TypesGenerator {
	return &TypesGenerator{cfg: cfg}
}

// Generate writes the type declarations for one proto file and returns the file
// plus the renderer bound to it. The plan supplies the imports and helper
// decisions; the client generator reuses the renderer, so a service signature
// references a sibling type by its local name and imports stay in one place.
func (g *TypesGenerator) Generate(fp *plan.FilePlan) (*codegen.File, *Renderer) {
	f := fp.Model
	g.file = codegen.NewFile(naming.Header(pluginName, f.ProtoPath))
	for _, imp := range fp.Imports {
		g.file.AddImport(imp.Module, imp.Alias)
	}
	g.local = map[protoreflect.FullName]string{}

	for _, m := range allMessages(f.Messages) {
		g.local[m.FullName] = m.TSName
	}
	for _, e := range allEnums(f) {
		g.local[e.FullName] = e.TSName
	}
	g.render = NewRenderer(g.cfg, fp, g.local)

	wrote := false
	for _, e := range f.Enums {
		if wrote {
			g.file.P("")
		}
		g.writeEnum(e)
		wrote = true
	}
	for _, m := range f.Messages {
		if wrote {
			g.file.P("")
		}
		g.writeMessage(m)
		wrote = true
	}

	return g.file, g.render
}

// writeEnum emits one enum declaration.
func (g *TypesGenerator) writeEnum(e *model.Enum) {
	g.comment(e.Comment, g.file.Depth())

	switch g.cfg.EnumStyle {
	case "const":
		g.file.P("export const %s = {", e.TSName)
		g.file.Indent(func() {
			for _, v := range e.Values {
				g.comment(v.Comment, g.file.Depth())
				g.file.P("%s: %q,", v.Name, v.Name)
			}
		})
		g.file.P("} as const;")
		g.file.P("")
		g.file.P("export type %s = (typeof %s)[keyof typeof %s];", e.TSName, e.TSName, e.TSName)

	case "enum":
		g.file.P("export enum %s {", e.TSName)
		g.file.Indent(func() {
			for _, v := range e.Values {
				g.comment(v.Comment, g.file.Depth())
				g.file.P("%s = %q,", v.Name, v.Name)
			}
		})
		g.file.P("}")

	default: // union
		g.file.P("export type %s =", e.TSName)
		g.file.Indent(func() {
			for i, v := range e.Values {
				if i == len(e.Values)-1 {
					g.file.P("| %q;", v.Name)
					continue
				}
				g.file.P("| %q", v.Name)
			}
		})
	}
}

// writeMessage emits one message declaration, then its nested enums and
// messages in declaration order.
func (g *TypesGenerator) writeMessage(m *model.Message) {
	g.comment(m.Comment, g.file.Depth())

	if g.cfg.OneofStyle == "union" && len(m.Oneofs) > 0 {
		g.writeOneofUnion(m)
	} else {
		g.writeFlatObject(m)
	}

	for _, e := range m.Enums {
		g.file.P("")
		g.writeEnum(e)
	}
	for _, nested := range m.Messages {
		g.file.P("")
		g.writeMessage(nested)
	}
}

// writeFlatObject emits the plain object form: every field optional.
func (g *TypesGenerator) writeFlatObject(m *model.Message) {
	if len(m.Fields) == 0 {
		// An empty message is `{}` on the wire, which leaves no members to name.
		g.file.P("export type %s = Record<string, never>;", m.TSName)
		return
	}
	g.file.P("export type %s = {", m.TSName)
	g.file.Indent(func() {
		for _, f := range m.Fields {
			g.comment(f.Comment, g.file.Depth())
			g.file.P("%s?: %s;", codegen.Property(f.Name), g.fieldType(f))
		}
	})
	g.file.P("};")
}

// writeOneofUnion emits the mutually exclusive union form: a member of a oneof
// becomes an alternative that sets it and forbids its siblings with `?: never`.
//
// proto3 has an important case the union must represent: a oneof may be *unset*, and
// the wire form is then simply the message with none of those fields present. So every
// group's union includes a "no member chosen" arm. Without it, a response that leaves
// the oneof unset would not type-check against its own generated type, which is the
// situation a server returning an unstamped Book would create.
//
// Several oneofs in one message must not be combined as a cartesian product: proto3
// allows a member of one group to be set while another group stays unset, and the
// product can express neither that combination nor a single group's all-unset arm.
// Each group therefore contributes its own union, and the groups are intersected.
func (g *TypesGenerator) writeOneofUnion(m *model.Message) {
	plain, groups := splitOneofs(m)
	if len(groups) == 0 {
		// Every oneof has at most one member, where "set" and "unset" are already
		// an optional property.
		g.writeFlatObject(m)
		return
	}
	if len(groups) == 1 {
		g.writeSingleOneofUnion(m.TSName, plain, groups[0].Fields)
		return
	}
	g.writeIntersectionUnion(m.TSName, plain, groups)
}

// splitOneofs separates fields that are plain optional properties from oneofs with
// a real choice. A single-member oneof has no combination to enforce, so its member
// is emitted as a plain optional property.
func splitOneofs(m *model.Message) (plain []*model.Field, groups []*model.Oneof) {
	for _, f := range m.Fields {
		if f.Oneof == nil || len(f.Oneof.Fields) == 1 {
			plain = append(plain, f)
		}
	}
	for _, o := range m.Oneofs {
		if len(o.Fields) > 1 {
			groups = append(groups, o)
		}
	}
	return plain, groups
}

// writeSingleOneofUnion emits the one-group form, which is linear in the number of
// members and leaves the documented output for the common case unchanged.
func (g *TypesGenerator) writeSingleOneofUnion(name string, plain, members []*model.Field) {
	g.file.P("export type %s =", name)
	g.file.Indent(func() {
		for _, f := range members {
			g.writeArm(plain, members, []*model.Field{f}, "")
		}
		// The all-unset arm: every oneof member is absent. This is the shape of a
		// message whose oneof was never set, which proto3 permits.
		g.writeArm(plain, members, nil, ";")
	})
}

// writeIntersectionUnion emits one union per oneof and intersects them with the
// plain fields. Each group stays independent, so `{ a1 }`, `{ b2 }` and `{}` are
// all valid while two members of the same group remain mutually exclusive. The
// output grows with the number of members, not their product.
func (g *TypesGenerator) writeIntersectionUnion(name string, plain []*model.Field, groups []*model.Oneof) {
	prefix := "export type " + name + " = "
	if len(plain) > 0 {
		g.file.P("%s{", prefix)
		g.file.Indent(func() {
			for _, f := range plain {
				g.file.P("%s?: %s;", codegen.Property(f.Name), g.fieldType(f))
			}
		})
	}
	for i, o := range groups {
		switch {
		case i > 0:
			g.file.P(") & (")
		case len(plain) > 0:
			g.file.P("} & (")
		default:
			g.file.P("%s(", prefix)
		}
		g.file.Indent(func() {
			for _, f := range o.Fields {
				g.writeArm(nil, o.Fields, []*model.Field{f}, "")
			}
			g.writeArm(nil, o.Fields, nil, "")
		})
	}
	g.file.P(");")
}

// writeArm emits one alternative of a oneof union. Passing an empty set produces the
// arm in which no oneof member is set, which proto3 permits.
func (g *TypesGenerator) writeArm(plain, members, set []*model.Field, terminator string) {
	chosen := make(map[string]bool, len(set))
	for _, f := range set {
		chosen[f.Name] = true
	}

	g.file.P("| {")
	g.file.Indent(func() {
		for _, f := range plain {
			g.file.P("%s?: %s;", codegen.Property(f.Name), g.fieldType(f))
		}
		for _, f := range set {
			g.file.P("%s: %s;", codegen.Property(f.Name), g.fieldType(f))
		}
		for _, f := range members {
			if chosen[f.Name] {
				continue
			}
			g.file.P("%s?: never;", codegen.Property(f.Name))
		}
	})
	if terminator == "" {
		g.file.P("}")
		return
	}
	g.file.P("}%s", terminator)
}

// fieldType renders a field's TypeScript type.
func (g *TypesGenerator) fieldType(f *model.Field) string {
	return g.render.Type(f.Type, f.Cardinality == model.Repeated)
}

// comment writes a JSDoc block at the current indent level.
func (g *TypesGenerator) comment(text string, depth int) {
	if !g.cfg.EmitComment {
		return
	}
	doc := codegen.JSDoc(text, strings.Repeat("  ", depth))
	if doc == "" {
		return
	}
	// JSDoc is rendered with its own indent, so it must not be re-indented.
	g.file.PVerbatim(doc)
}

// allMessages lists every message of a file, nested ones included, in
// declaration order.
func allMessages(msgs []*model.Message) []*model.Message {
	var out []*model.Message
	var walk func([]*model.Message)
	walk = func(list []*model.Message) {
		for _, m := range list {
			out = append(out, m)
			walk(m.Messages)
		}
	}
	walk(msgs)
	return out
}

// allEnums lists every enum of a file, nested ones included.
func allEnums(f *model.File) []*model.Enum {
	out := append([]*model.Enum{}, f.Enums...)
	var walk func([]*model.Message)
	walk = func(msgs []*model.Message) {
		for _, m := range msgs {
			out = append(out, m.Enums...)
			walk(m.Messages)
		}
	}
	walk(f.Messages)
	return out
}
