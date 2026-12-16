package plan

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
)

// collector walks every type expression the renderers will emit, in emission
// order, recording namespace imports and whether JsonValue is needed. It also
// rejects a type reference the renderers could only turn into `unknown`.
type collector struct {
	cfg       *config.Options
	source    string
	fp        *FilePlan
	imports   *codegen.ImportSet
	jsonValue bool
}

func (c *collector) collectFile(f *model.File) error {
	// Enums declare no type references. Messages are emitted in declaration
	// order, each message before its nested messages.
	for _, m := range f.Messages {
		if err := c.collectMessage(m); err != nil {
			return err
		}
	}
	// Client signatures are emitted service by service, binding by binding:
	// request type first, then response type.
	for _, svc := range f.Services {
		for _, m := range svc.Methods {
			for _, b := range m.Bindings {
				where := svc.Name + "." + m.Name
				if err := c.collectMessageType(m.Input, where+" request"); err != nil {
					return err
				}
				if b.ResponseBodyAccess != nil {
					if err := c.collectType(b.ResponseBodyAccess.Type, where+" response_body"); err != nil {
						return err
					}
					continue
				}
				if err := c.collectMessageType(m.Output, where+" response"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (c *collector) collectMessage(m *model.Message) error {
	where := string(m.FullName)
	for _, f := range c.renderedFields(m) {
		if err := c.collectType(f.Type, where+"."+f.ProtoName); err != nil {
			return err
		}
	}
	for _, nested := range m.Messages {
		if err := c.collectMessage(nested); err != nil {
			return err
		}
	}
	return nil
}

// renderedFields returns fields in the order the type renderer first renders
// them, which decides alias assignment when two imports share a base alias.
func (c *collector) renderedFields(m *model.Message) []*model.Field {
	if c.cfg.OneofStyle != "union" || len(m.Oneofs) == 0 {
		return m.Fields
	}
	var plain []*model.Field
	for _, f := range m.Fields {
		if f.Oneof == nil || len(f.Oneof.Fields) == 1 {
			plain = append(plain, f)
		}
	}
	var groups []*model.Oneof
	for _, o := range m.Oneofs {
		if len(o.Fields) > 1 {
			groups = append(groups, o)
		}
	}
	if len(groups) == 0 {
		return m.Fields
	}
	out := append([]*model.Field{}, plain...)
	for _, o := range groups {
		out = append(out, o.Fields...)
	}
	return out
}

func (c *collector) collectType(t *model.Type, where string) error {
	if t == nil {
		return fmt.Errorf("%s: %s has an unresolved type", c.source, where)
	}
	if t.WKT != model.WKTNone {
		if wktNeedsJSON(t.WKT) {
			c.jsonValue = true
		}
		return nil
	}
	switch t.Kind {
	case model.KindMap:
		return c.collectType(t.MapValue, where+" map value")
	case model.KindAny:
		return nil
	case model.KindEnum:
		return c.collectEnum(t.Enum, where)
	case model.KindMessage:
		return c.collectMessageType(t.Message, where)
	default:
		if !isScalarKind(t.Scalar) {
			return fmt.Errorf("%s: %s has unsupported scalar kind %d", c.source, where, t.Scalar)
		}
		return nil
	}
}

func (c *collector) collectMessageType(m *model.Message, where string) error {
	if m == nil {
		return fmt.Errorf("%s: %s references an unresolved message", c.source, where)
	}
	if m.WKT != model.WKTNone {
		if wktNeedsJSON(m.WKT) {
			c.jsonValue = true
		}
		return nil
	}
	if m.File == nil {
		return fmt.Errorf("%s: %s references message %s, which has no generated file", c.source, where, m.FullName)
	}
	if m.File.ProtoPath == c.source {
		return nil
	}
	return c.addImport(m.File.ProtoPath, where)
}

func (c *collector) collectEnum(e *model.Enum, where string) error {
	if e == nil {
		return fmt.Errorf("%s: %s references an unresolved enum", c.source, where)
	}
	if model.IsNullValue(e.FullName) {
		return nil
	}
	if e.File == nil {
		return fmt.Errorf("%s: %s references enum %s, which has no generated file", c.source, where, e.FullName)
	}
	if e.File.ProtoPath == c.source {
		return nil
	}
	return c.addImport(e.File.ProtoPath, where)
}

func (c *collector) addImport(targetProto, where string) error {
	spec, baseAlias, ok := naming.ImportPath(c.cfg, c.source, targetProto)
	if !ok {
		return fmt.Errorf("%s: %s references %s, which cannot be imported", c.source, where, targetProto)
	}
	alias, exists := c.imports.Alias(spec)
	if !exists {
		alias = c.imports.Add(spec, baseAlias)
		c.fp.Imports = append(c.fp.Imports, ImportSpec{
			ProtoPath: targetProto,
			Module:    spec,
			Alias:     alias,
		})
	}
	c.fp.importsByProto[targetProto] = ImportSpec{
		ProtoPath: targetProto,
		Module:    spec,
		Alias:     alias,
	}
	return nil
}

func wktNeedsJSON(w model.WKT) bool {
	return w == model.WKTStruct || w == model.WKTValue || w == model.WKTListValue
}

func isScalarKind(k protoreflect.Kind) bool {
	switch k {
	case protoreflect.DoubleKind, protoreflect.FloatKind,
		protoreflect.Int64Kind, protoreflect.Uint64Kind, protoreflect.Int32Kind,
		protoreflect.Fixed64Kind, protoreflect.Fixed32Kind, protoreflect.BoolKind,
		protoreflect.StringKind, protoreflect.BytesKind, protoreflect.Uint32Kind,
		protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind, protoreflect.Sint32Kind,
		protoreflect.Sint64Kind:
		return true
	}
	return false
}
