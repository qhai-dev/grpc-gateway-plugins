package codegen

// HelperKind identifies a fixed TypeScript helper that can be inlined into a
// generated file. The plan decides which helpers a file needs; this package
// owns their TypeScript text and the identifiers they declare.
type HelperKind int

const (
	// HelperJSONValue is the recursive JsonValue alias used by Struct, Value and
	// ListValue.
	HelperJSONValue HelperKind = iota
	// HelperTransportContract is the application-injected HttpRequest contract.
	HelperTransportContract
	// HelperEncodePathSegments encodes a multi-segment path variable segment by
	// segment, so slashes in a value stay path separators.
	HelperEncodePathSegments
)

// HelperSpec is one fixed helper's TypeScript definition.
type HelperSpec struct {
	Name string
	// Reserved lists every identifier the helper declares. Empty means Name.
	Reserved []string
	// Priority orders helpers after the type declarations; lower is written first.
	Priority int
	Write    func(*File)
}

// ReservedNames lists every identifier the helper declares.
func (s HelperSpec) ReservedNames() []string {
	if len(s.Reserved) == 0 {
		return []string{s.Name}
	}
	return s.Reserved
}

// HelperSpecFor returns the specification of a helper kind.
func HelperSpecFor(kind HelperKind) HelperSpec {
	switch kind {
	case HelperJSONValue:
		return HelperSpec{
			Name:     "JsonValue",
			Priority: 10,
			Write: func(f *File) {
				f.P("type JsonValue =")
				f.Indent(func() {
					f.P("| null")
					f.P("| boolean")
					f.P("| number")
					f.P("| string")
					f.P("| JsonValue[]")
					f.P("| { [key: string]: JsonValue };")
				})
			},
		}
	case HelperTransportContract:
		return HelperSpec{
			Name:     "HttpRequest",
			Reserved: []string{"HttpRequest", "HttpRequestOptions", "HttpCallOptions"},
			Priority: 20,
			Write:    WriteTransportTypes,
		}
	case HelperEncodePathSegments:
		return HelperSpec{
			Name:     "encodePathSegments",
			Priority: 30,
			Write: func(f *File) {
				f.PVerbatim(`const encodePathSegments = (value: unknown): string =>
  String(value)
    .split("/")
    .map(encodeURIComponent)
    .join("/");`)
			},
		}
	}
	return HelperSpec{}
}

// WriteHelper writes the TypeScript definition of a helper into f.
func WriteHelper(f *File, kind HelperKind) {
	HelperSpecFor(kind).Write(f)
}

// QueryEncode is the conversion a query parameter value needs before it is
// appended to URLSearchParams.
type QueryEncode int

const (
	QueryEncodeString QueryEncode = iota
	QueryEncodeJSON
)

// QueryEncoder returns the TypeScript function name that converts a query value.
func QueryEncoder(e QueryEncode) string {
	if e == QueryEncodeJSON {
		return "JSON.stringify"
	}
	return "String"
}

// WriteTransportTypes emits the fixed transport contract into a generated file.
//
// The three declarations live in every generated .pb.gw.ts rather than in a
// shared runtime module: each file is then self-contained, and an application
// can implement HttpRequest once and pass it to any factory. The transport is
// deliberately injected; the generator never emits a runtime implementation.
func WriteTransportTypes(f *File) {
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
