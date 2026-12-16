package generator

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/plan"
)

// Renderer renders proto types as TypeScript type expressions for one output
// file. Imports and helper needs were decided by the plan; the renderer only
// resolves names.
type Renderer struct {
	cfg *config.Options
	fp  *plan.FilePlan
	// local maps a proto type name to the TypeScript name declared in the types
	// file of the same proto.
	local map[protoreflect.FullName]string
}

// NewRenderer starts a renderer for one output file.
func NewRenderer(cfg *config.Options, fp *plan.FilePlan, local map[protoreflect.FullName]string) *Renderer {
	return &Renderer{cfg: cfg, fp: fp, local: local}
}

// Type renders a field's type, adding [] for repeated fields.
//
// Parentheses around the element are only emitted when the element contains a
// union or an object literal, where `[]` would otherwise bind wrongly.
func (r *Renderer) Type(t *model.Type, repeated bool) string {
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
func (r *Renderer) Base(t *model.Type) string {
	if t == nil {
		return "unknown"
	}
	// A well-known type is inlined before its Kind is considered: Timestamp is a
	// message on the wire but a string in the JSON form this SDK speaks, and
	// Struct/Value are messages that map to JsonValue.
	if t.WKT != model.WKTNone {
		return r.wkt(t.WKT)
	}
	switch t.Kind {
	case model.KindMap:
		// JSON object keys are always strings, whatever the proto key type is.
		return fmt.Sprintf("Record<string, %s>", r.Base(t.MapValue))

	case model.KindAny:
		return `{ "@type": string; [key: string]: unknown }`

	case model.KindEnum:
		return r.enum(t.Enum)

	case model.KindMessage:
		return r.message(t.Message)

	default:
		return r.scalar(t)
	}
}

// WKT renders a well-known type as the TypeScript type protojson produces.
func (r *Renderer) WKT(w model.WKT) string { return r.wkt(w) }

func (r *Renderer) wkt(w model.WKT) string {
	switch w {
	case model.WKTTimestamp:
		return "string" // RFC3339
	case model.WKTDuration:
		return "string" // e.g. "3.5s"
	case model.WKTFieldMask:
		return "string" // comma-separated paths
	case model.WKTEmpty:
		return "Record<string, never>"
	case model.WKTStruct:
		return "Record<string, JsonValue>"
	case model.WKTValue:
		return "JsonValue"
	case model.WKTListValue:
		return "JsonValue[]"
	case model.WKTAny:
		return `{ "@type": string; [key: string]: unknown }`
	case model.WKTDoubleValue, model.WKTFloatValue, model.WKTInt32Value, model.WKTUInt32Value:
		return "number | null"
	case model.WKTInt64Value, model.WKTUInt64Value:
		if r.cfg.LongType == "number" {
			return "number | null"
		}
		return "string | null"
	case model.WKTBoolValue:
		return "boolean | null"
	case model.WKTStringValue, model.WKTBytesValue:
		return "string | null"
	}
	return "unknown"
}

func (r *Renderer) scalar(t *model.Type) string {
	switch t.Scalar {
	case protoreflect.DoubleKind, protoreflect.FloatKind,
		protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "number"

	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		// Matches protojson, which writes 64-bit integers as strings to avoid
		// precision loss past Number.MAX_SAFE_INTEGER.
		if r.cfg.LongType == "number" {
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

// message renders a message reference using the alias assigned by the plan.
func (r *Renderer) message(m *model.Message) string {
	if m == nil {
		return "unknown"
	}
	if name, ok := r.local[m.FullName]; ok {
		return name
	}
	if m.File == nil || r.fp == nil {
		return "unknown"
	}
	alias, ok := r.fp.AliasFor(m.File.ProtoPath)
	if !ok {
		return "unknown"
	}
	return alias + "." + m.TSName
}

// Message renders a message reference by proto name, for callers that only have
// the model node.
func (r *Renderer) Message(m *model.Message) string { return r.message(m) }

// enum renders an enum reference using the alias assigned by the plan.
func (r *Renderer) enum(e *model.Enum) string {
	if e == nil {
		// A lookup failure is a bug in the model, not a null enum. Rendering
		// `unknown` keeps the file compiling without claiming a wrong type.
		return "unknown"
	}
	if model.IsNullValue(e.FullName) {
		return "null"
	}
	if name, ok := r.local[e.FullName]; ok {
		return name
	}
	if e.File == nil || r.fp == nil {
		return "unknown"
	}
	alias, ok := r.fp.AliasFor(e.File.ProtoPath)
	if !ok {
		return "unknown"
	}
	return alias + "." + e.TSName
}

// Enum renders an enum reference by model node.
func (r *Renderer) Enum(e *model.Enum) string { return r.enum(e) }
