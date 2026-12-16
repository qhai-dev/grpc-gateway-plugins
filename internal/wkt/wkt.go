// Package wkt classifies google.protobuf well-known types. Well-known types are
// inlined as TypeScript primitives: no file is generated for
// google/protobuf/*.proto and no import is emitted for them.
package wkt

import "google.golang.org/protobuf/reflect/protoreflect"

// Kind is the well-known-type flavour of a message.
type Kind int

const (
	// None is an ordinary message.
	None Kind = iota
	Timestamp
	Duration
	FieldMask
	Struct
	Value
	ListValue
	Empty
	Any
	DoubleValue
	FloatValue
	Int64Value
	UInt64Value
	Int32Value
	UInt32Value
	BoolValue
	StringValue
	BytesValue
)

// Classify reports the well-known-type flavour of a message.
func Classify(msg protoreflect.MessageDescriptor) Kind {
	if msg == nil {
		return None
	}
	return byName[string(msg.FullName())]
}

// IsQueryLeaf reports whether a well-known type is parsed by the gateway from a
// single query string. Flattening it would emit parameters the gateway cannot
// read.
func IsQueryLeaf(msg protoreflect.MessageDescriptor) bool {
	return Classify(msg) != None
}

var byName = map[string]Kind{
	"google.protobuf.Timestamp":   Timestamp,
	"google.protobuf.Duration":    Duration,
	"google.protobuf.FieldMask":   FieldMask,
	"google.protobuf.Struct":      Struct,
	"google.protobuf.Value":       Value,
	"google.protobuf.ListValue":   ListValue,
	"google.protobuf.Empty":       Empty,
	"google.protobuf.Any":         Any,
	"google.protobuf.DoubleValue": DoubleValue,
	"google.protobuf.FloatValue":  FloatValue,
	"google.protobuf.Int64Value":  Int64Value,
	"google.protobuf.UInt64Value": UInt64Value,
	"google.protobuf.Int32Value":  Int32Value,
	"google.protobuf.UInt32Value": UInt32Value,
	"google.protobuf.BoolValue":   BoolValue,
	"google.protobuf.StringValue": StringValue,
	"google.protobuf.BytesValue":  BytesValue,
}
