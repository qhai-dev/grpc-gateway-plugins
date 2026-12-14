package contract

import (
	"strings"
	"unicode"
)

// FieldName returns the property name emitted for a proto field.
//
// protojson accepts both names on input, but the response side depends on the
// gateway marshaler, so use_proto_names must match the gateway's configuration.
func (o *Options) FieldName(jsonName, protoName string) string {
	if o.UseProtoNames {
		return protoName
	}
	return jsonName
}

// TypeName builds the TypeScript name for a message or enum, folding nesting
// into the name protoc-gen-go style: Outer_Inner.
func (o *Options) TypeName(parts []string) string {
	return strings.Join(parts, o.NestedNameSeparator)
}

// LowerCamel converts a proto identifier to lowerCamelCase for a TS member:
// GetUser -> getUser, ListURLs -> listURLs, HTTPClient -> httpClient.
func LowerCamel(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)

	end := 0
	for end < len(runes) && unicode.IsUpper(runes[end]) {
		end++
	}
	if end == 0 {
		return s
	}

	keepLast := 0
	if end < len(runes) && end >= 3 {
		rest := 0
		for i := end; i < len(runes) && unicode.IsLower(runes[i]); i++ {
			rest++
		}
		if rest > 1 {
			keepLast = 1
		}
	}

	for i := 0; i < end-keepLast; i++ {
		runes[i] = unicode.ToLower(runes[i])
	}
	return string(runes)
}

// UpperCamel ensures a leading capital, so an unconventional service name still
// produces a conventional exported identifier.
func UpperCamel(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// ClientName is the exported interface name for a service:
// UserService -> UserServiceClient.
func ClientName(serviceName string) string {
	return UpperCamel(serviceName) + "Client"
}

// FactoryName is the exported factory for a service:
// UserService -> createUserServiceClient.
func FactoryName(serviceName string) string {
	return "create" + UpperCamel(serviceName) + "Client"
}
