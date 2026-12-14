package generator

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/data"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/ts"
)

// Renderer renders proto types as TypeScript type expressions for one output
// file and records the namespace imports those expressions need.
type Renderer struct {
	contract *contract.Options
	file     *ts.File
	// currentProto is the proto file being generated; types declared in the file
	// it corresponds to are rendered through the local-name table.
	currentProto string
	// local maps a proto type name to the TypeScript name declared in the types
	// file of the same proto.
	local map[protoreflect.FullName]string
	// NeedJSON records that a JsonValue alias must be emitted in the file.
	NeedJSON bool
}

// NewRenderer starts a renderer for one output file.
func NewRenderer(c *contract.Options, file *ts.File, currentProto string, local map[protoreflect.FullName]string) *Renderer {
	return &Renderer{contract: c, file: file, currentProto: currentProto, local: local}
}

// Type renders a field's type, adding [] for repeated fields.
//
// Parentheses around the element are only emitted when the element contains a
// union or an object literal, where `[]` would otherwise bind wrongly.
func (r *Renderer) Type(t *data.Type, repeated bool) string {
	base := r.Base(t)
	if !repeated {
		return base
	}
	if strings.ContainsAny(base, "|&") || strings.HasPrefix(base, "{") {
		return "(" + base + ")[]"
	}
	return base + "[]"
}

// Base renders the TypeScript type for a proto type.
func (r *Renderer) Base(t *data.Type) string {
	if t == nil {
		return "unknown"
	}
	// A well-known type is inlined before its Kind is considered: Timestamp is a
	// message on the wire but a string in the JSON form this SDK speaks, and
	// Struct/Value are messages that map to JsonValue.
	if t.WKT != data.WKTNone {
		return r.wkt(t.WKT)
	}
	switch t.Kind {
	case data.KindMap:
		// JSON object keys are always strings, whatever the proto key type is.
		return fmt.Sprintf("Record<string, %s>", r.Base(t.MapValue))

	case data.KindAny:
		return `{ "@type": string; [key: string]: unknown }`

	case data.KindEnum:
		return r.enum(t.Enum)

	case data.KindMessage:
		return r.message(t.Message)

	default:
		return r.scalar(t)
	}
}

// WKT renders a well-known type as the TypeScript type protojson produces.
func (r *Renderer) WKT(w data.WKT) string { return r.wkt(w) }

func (r *Renderer) wkt(w data.WKT) string {
	switch w {
	case data.WKTTimestamp:
		return "string" // RFC3339
	case data.WKTDuration:
		return "string" // e.g. "3.5s"
	case data.WKTFieldMask:
		return "string" // comma-separated paths
	case data.WKTEmpty:
		return "Record<string, never>"
	case data.WKTStruct:
		r.NeedJSON = true
		return "Record<string, JsonValue>"
	case data.WKTValue:
		r.NeedJSON = true
		return "JsonValue"
	case data.WKTListValue:
		r.NeedJSON = true
		return "JsonValue[]"
	case data.WKTAny:
		return `{ "@type": string; [key: string]: unknown }`
	case data.WKTDoubleValue, data.WKTFloatValue, data.WKTInt32Value, data.WKTUInt32Value:
		return "number | null"
	case data.WKTInt64Value, data.WKTUInt64Value:
		if r.contract.LongType == "number" {
			return "number | null"
		}
		return "string | null"
	case data.WKTBoolValue:
		return "boolean | null"
	case data.WKTStringValue, data.WKTBytesValue:
		return "string | null"
	}
	return "unknown"
}

func (r *Renderer) scalar(t *data.Type) string {
	switch t.Scalar {
	case protoreflect.DoubleKind, protoreflect.FloatKind,
		protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "number"

	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		// Matches protojson, which writes 64-bit integers as strings to avoid
		// precision loss past Number.MAX_SAFE_INTEGER.
		if r.contract.LongType == "number" {
			return "number"
		}
		return "string"

	case protoreflect.BoolKind:
		return "boolean"

	case protoreflect.StringKind, protoreflect.BytesKind:
		// bytes is base64 in protojson.
		return "string"

	case protoreflect.EnumKind:
		// A bare enum kind without an model enum node carries no name; the only
		// scalar-shaped enum is NullValue, which the enum renderer handles. This
		// path means the enum was lost, so say so instead of pretending it is
		// null.
		return "unknown"

	default:
		return "unknown"
	}
}

// message renders a message reference, importing it from another generated file
// when needed.
func (r *Renderer) message(m *data.Message) string {
	if m == nil {
		return "unknown"
	}
	if name, ok := r.local[m.FullName]; ok {
		return name
	}
	if m.File == nil {
		// A type from a proto the contract never generates, and not a
		// well-known type either: nothing sane to name it with.
		return "unknown"
	}
	spec, alias, ok := r.contract.ImportPath(r.currentProto, m.File.ProtoPath)
	if !ok {
		return "unknown"
	}
	alias = r.file.AddNamespaceImport(spec, alias)
	return alias + "." + m.TSName
}

// Message renders a message reference by proto name, for callers that only have
// the model node.
func (r *Renderer) Message(m *data.Message) string { return r.message(m) }

// enum renders an enum reference.
func (r *Renderer) enum(e *data.Enum) string {
	if e == nil {
		// A lookup failure is a bug in the model, not a null enum. Rendering
		// `unknown` keeps the file compiling without claiming a wrong type.
		return "unknown"
	}
	if data.IsNullValue(e.FullName) {
		return "null"
	}
	if name, ok := r.local[e.FullName]; ok {
		return name
	}
	if e.File == nil {
		return "unknown"
	}
	spec, alias, ok := r.contract.ImportPath(r.currentProto, e.File.ProtoPath)
	if !ok {
		return "unknown"
	}
	alias = r.file.AddNamespaceImport(spec, alias)
	return alias + "." + e.TSName
}

// Enum renders an enum reference by model node.
func (r *Renderer) Enum(e *data.Enum) string { return r.enum(e) }

// WritesJSONAlias reports whether Struct/Value/ListValue were rendered, meaning
// the file needs the JsonValue helper.
func (r *Renderer) WritesJSONAlias() bool { return r.NeedJSON }

// WriteJSONAlias emits the recursive JsonValue helper at the current indent.
func (r *Renderer) WriteJSONAlias() {
	r.file.P("type JsonValue =")
	r.file.Indent(func() {
		r.file.P("| null")
		r.file.P("| boolean")
		r.file.P("| number")
		r.file.P("| string")
		r.file.P("| JsonValue[]")
		r.file.P("| { [key: string]: JsonValue };")
	})
}
