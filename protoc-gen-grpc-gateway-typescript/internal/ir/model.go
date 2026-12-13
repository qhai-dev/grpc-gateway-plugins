// Package ir defines the intermediate representation consumed by the TypeScript
// type and client renderers.
package ir

import (
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// IR is the resolved view of one CodeGeneratorRequest.
type IR struct {
	// Files holds only the files that are actually generated, in request order.
	Files []*File

	messages map[protoreflect.FullName]*Message
	enums    map[protoreflect.FullName]*Enum
}

// File is one proto file scheduled for generation.
type File struct {
	Proto      *protogen.File
	ProtoPath  string
	Package    string
	OutputBase string
	Comment    string

	Messages []*Message
	Enums    []*Enum
	Services []*Service

	ir *IR
}

// IsEmpty reports whether the file declares no messages, enums or services.
// Nested declarations cannot exist without a top-level message or enum, so
// checking the top level is enough.
func (f *File) IsEmpty() bool {
	return len(f.Messages) == 0 && len(f.Enums) == 0 && len(f.Services) == 0
}

// Message is a proto message with its TypeScript name resolved.
type Message struct {
	// TSName is the name used inside its own file: Outer_Inner for nested types.
	TSName string
	// FullName is the proto full name.
	FullName protoreflect.FullName
	Comment  string

	Fields   []*Field
	Oneofs   []*Oneof
	Messages []*Message
	Enums    []*Enum

	// WKT classifies well-known types, which are inlined as TS primitives and
	// never imported from a generated file.
	WKT WKT

	// File is nil for well-known types from google/protobuf, which are never
	// generated.
	File *File

	Proto *protogen.Message
}

// Enum is a proto enum with its TypeScript name resolved.
type Enum struct {
	TSName   string
	FullName protoreflect.FullName
	Comment  string
	Values   []*EnumValue
	File     *File

	Proto *protogen.Enum
}

// EnumValue is one member of an enum.
type EnumValue struct {
	Name    string
	Number  int32
	Comment string
}

// Field is one proto field with everything the generators need.
type Field struct {
	// Name is the property name emitted in TypeScript: json_name by default,
	// the proto name when use_proto_names=true.
	Name string
	// ProtoName is always the descriptor's name.
	ProtoName string
	// JSONName is the descriptor's canonical JSON name.
	JSONName string
	Comment  string

	Type        *Type
	Cardinality Cardinality
	// Oneof is the containing business oneof, or nil. Synthetic oneofs created
	// for proto3 optional fields are never reported here.
	Oneof *Oneof

	Proto *protogen.Field
}

// Oneof is a business oneof; synthetic ones are excluded.
type Oneof struct {
	Name   string
	Fields []*Field
}

// Put registers a message in the lookup index.
func (i *IR) putMessage(m *Message) { i.messages[m.FullName] = m }

// putEnum registers an enum in the lookup index.
func (i *IR) putEnum(e *Enum) { i.enums[e.FullName] = e }

// LookupMessage resolves a proto full name.
func (i *IR) LookupMessage(name protoreflect.FullName) *Message { return i.messages[name] }

// LookupEnum resolves a proto full name.
func (i *IR) LookupEnum(name protoreflect.FullName) *Enum { return i.enums[name] }
