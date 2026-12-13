// Package ir builds the shared intermediate representation from a protogen
// request.
package ir

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/contract"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/httprule"
)

// BuildOptions tunes IR construction for the client generator.
type BuildOptions struct {
	// Services enables service and google.api.http resolution. It is false for
	// client_style=none, where a types-only run must not fail on an annotation it
	// never uses.
	Services bool
	// AdditionalBindings is "ignore" or "methods".
	AdditionalBindings string
	// StrictHTTP errors on methods without a google.api.http rule.
	StrictHTTP bool
	// Streaming is "skip" or "error".
	Streaming string
}

// Builder resolves protogen descriptors into an IR.
type Builder struct {
	contract *contract.Options
	opts     BuildOptions
	ir       *IR

	// generated marks the files that will produce output. A name collision only
	// breaks the build inside such a file; an imported proto we do not generate
	// is somebody else's file.
	generated map[*File]bool
	// names maps each generated file's TypeScript names to the proto full name
	// that claimed them, so flattening cannot silently produce duplicates.
	names map[*File]map[string]protoreflect.FullName
	err   error
}

// NewBuilder starts a builder.
func NewBuilder(c *contract.Options, opts BuildOptions) *Builder {
	return &Builder{
		contract:  c,
		opts:      opts,
		generated: map[*File]bool{},
		names:     map[*File]map[string]protoreflect.FullName{},
		ir: &IR{
			messages: map[protoreflect.FullName]*Message{},
			enums:    map[protoreflect.FullName]*Enum{},
		},
	}
}

// Build indexes every file in the request and returns the IR.
//
// Every file is indexed, including imports that are never generated: a field may
// reference a type from an imported proto, and that type still has to be named.
// Only files that protogen marks for generation produce output.
func (b *Builder) Build(gen *protogen.Plugin) (*IR, error) {
	// Pass 1: create a File node for every proto file, so that a type can always
	// name the file it belongs to regardless of request order.
	//
	// The index is keyed by proto path, not package: a package may span several
	// files (google.type, google.api, and most business APIs do), and keying by
	// package made every file in it share the last file node, so cross-file
	// references resolved to the wrong proto or to the file itself.
	files := make(map[string]*File, len(gen.Files))
	for _, f := range gen.Files {
		file := &File{
			Proto:      f,
			ProtoPath:  f.Desc.Path(),
			Package:    string(f.Desc.Package()),
			OutputBase: contract.FileBase(f.Desc.Path()),
		}
		files[f.Desc.Path()] = file
		if f.Generate && !b.contract.SkipProto(f.Desc.Path()) {
			b.ir.Files = append(b.ir.Files, file)
			b.generated[file] = true
		}
	}

	// Pass 2: index every message and enum before resolving any field, so a
	// forward reference inside the same file resolves.
	for _, f := range gen.Files {
		file := files[f.Desc.Path()]
		for _, e := range f.Enums {
			b.indexEnum(e, file, nil)
		}
		for _, m := range f.Messages {
			b.indexMessage(m, file, nil)
		}
	}
	if b.err != nil {
		return nil, b.err
	}

	// Pass 3: fill in fields for generated files only.
	for _, file := range b.ir.Files {
		b.resolveFile(file)
		if !b.opts.Services {
			continue
		}
		if err := b.resolveServices(file); err != nil {
			return nil, err
		}
	}

	return b.ir, nil
}

// indexEnum registers one enum, nesting included in its TypeScript name.
func (b *Builder) indexEnum(pe *protogen.Enum, file *File, scope []string) {
	parts := append(append([]string{}, scope...), string(pe.Desc.Name()))
	e := &Enum{
		TSName:   b.contract.TypeName(parts),
		FullName: pe.Desc.FullName(),
		File:     file,
		Proto:    pe,
	}
	b.reserve(file, e.TSName, e.FullName)
	for _, v := range pe.Values {
		e.Values = append(e.Values, &EnumValue{
			Name:    string(v.Desc.Name()),
			Number:  int32(v.Desc.Number()),
			Comment: string(v.Comments.Leading),
		})
	}
	b.ir.putEnum(e)
}

// indexMessage registers one message and recurses into its children.
func (b *Builder) indexMessage(pm *protogen.Message, file *File, scope []string) {
	if pm.Desc.IsMapEntry() {
		return
	}
	parts := append(append([]string{}, scope...), string(pm.Desc.Name()))
	m := &Message{
		TSName:   b.contract.TypeName(parts),
		FullName: pm.Desc.FullName(),
		WKT:      ClassifyMessage(pm.Desc),
		File:     file,
		Proto:    pm,
	}
	b.reserve(file, m.TSName, m.FullName)
	b.ir.putMessage(m)

	for _, e := range pm.Enums {
		b.indexEnum(e, file, parts)
	}
	for _, nested := range pm.Messages {
		b.indexMessage(nested, file, parts)
	}
}

// reserve records the TypeScript name a declaration will use and reports the
// first collision inside a generated file.
//
// Folding nesting into a name is not injective: Outer.Inner and the top-level
// Outer_Inner both become Outer_Inner, and the emitted file would contain two
// declarations with one name, which TypeScript rejects (TS2300). Silently
// renaming one of them would silently change the contract, so generation stops
// and asks for a rename instead.
func (b *Builder) reserve(file *File, tsName string, fullName protoreflect.FullName) {
	if b.err != nil {
		return
	}
	byName := b.names[file]
	if byName == nil {
		byName = map[string]protoreflect.FullName{}
		b.names[file] = byName
	}
	if prev, ok := byName[tsName]; ok {
		if b.generated[file] {
			b.err = fmt.Errorf(
				"%s: TypeScript name %q is declared by both %s and %s; rename one of them or choose a different nested_name_separator",
				file.ProtoPath, tsName, prev, fullName,
			)
		}
		return
	}
	byName[tsName] = fullName
}

// resolveFile attaches fields, oneofs and nested declarations, using protogen
// nodes because they carry the source comments.
func (b *Builder) resolveFile(file *File) {
	for _, pe := range file.Proto.Enums {
		if e := b.ir.LookupEnum(pe.Desc.FullName()); e != nil {
			e.Comment = string(pe.Comments.Leading)
			file.Enums = append(file.Enums, e)
		}
	}
	for _, pm := range file.Proto.Messages {
		if pm.Desc.IsMapEntry() {
			continue
		}
		file.Messages = append(file.Messages, b.resolveMessage(pm))
	}
}

func (b *Builder) resolveMessage(pm *protogen.Message) *Message {
	m := b.ir.LookupMessage(pm.Desc.FullName())
	if m == nil {
		return nil
	}
	m.Comment = string(pm.Comments.Leading)

	for _, pe := range pm.Enums {
		if e := b.ir.LookupEnum(pe.Desc.FullName()); e != nil {
			e.Comment = string(pe.Comments.Leading)
			m.Enums = append(m.Enums, e)
		}
	}
	for _, nested := range pm.Messages {
		if nested.Desc.IsMapEntry() {
			continue
		}
		if nm := b.resolveMessage(nested); nm != nil {
			m.Messages = append(m.Messages, nm)
		}
	}

	// A synthetic oneof exists only to carry proto3 `optional`; it must never be
	// modelled as a business oneof, or the field would be forced into a union.
	oneofs := make(map[string]*Oneof, len(pm.Oneofs))
	for _, po := range pm.Oneofs {
		if po.Desc.IsSynthetic() {
			continue
		}
		o := &Oneof{Name: string(po.Desc.Name())}
		oneofs[o.Name] = o
		m.Oneofs = append(m.Oneofs, o)
	}

	for _, pf := range pm.Fields {
		f := &Field{
			Name:      b.contract.FieldName(pf.Desc.JSONName(), string(pf.Desc.Name())),
			ProtoName: string(pf.Desc.Name()),
			JSONName:  pf.Desc.JSONName(),
			Comment:   string(pf.Comments.Leading),
			Type:      b.resolveType(pf.Desc),
			Proto:     pf,
		}
		if pf.Desc.IsList() {
			f.Cardinality = Repeated
		}
		if od := pf.Desc.ContainingOneof(); od != nil && !od.IsSynthetic() {
			if o, ok := oneofs[string(od.Name())]; ok {
				o.Fields = append(o.Fields, f)
				f.Oneof = o
			}
		}
		m.Fields = append(m.Fields, f)
	}
	return m
}

// resolveType maps a field descriptor to a Type.
func (b *Builder) resolveType(fd protoreflect.FieldDescriptor) *Type {
	if fd.IsMap() {
		// The key type never reaches the output: JSON object keys are always
		// strings, so only the value type is resolved.
		return &Type{
			Kind:     KindMap,
			MapValue: b.resolveSingular(fd.MapValue()),
		}
	}
	return b.resolveSingular(fd)
}

func (b *Builder) resolveSingular(fd protoreflect.FieldDescriptor) *Type {
	switch fd.Kind() {
	case protoreflect.EnumKind:
		// google.protobuf.NullValue also comes through here; the renderer turns
		// it into the TypeScript null type by name.
		return &Type{Kind: KindEnum, Enum: b.ir.LookupEnum(fd.Enum().FullName())}

	case protoreflect.MessageKind, protoreflect.GroupKind:
		wkt := ClassifyMessage(fd.Message())
		if wkt == WKTAny {
			return &Type{Kind: KindAny, WKT: WKTAny}
		}
		if wkt != WKTNone {
			return &Type{Kind: KindMessage, WKT: wkt}
		}
		return &Type{Kind: KindMessage, Message: b.ir.LookupMessage(fd.Message().FullName())}

	default:
		return &Type{Kind: KindScalar, Scalar: fd.Kind()}
	}
}

// resolveServices builds every service, method and HTTP binding of a generated
// file.
func (b *Builder) resolveServices(file *File) error {
	used := map[string]int{}

	for _, ps := range file.Proto.Services {
		svc := &Service{
			Name:        string(ps.Desc.Name()),
			Comment:     string(ps.Comments.Leading),
			ClientName:  contract.ClientName(string(ps.Desc.Name())),
			FactoryName: contract.FactoryName(string(ps.Desc.Name())),
			Proto:       ps,
		}
		for _, pm := range ps.Methods {
			m, err := b.buildMethod(pm, used)
			if err != nil {
				return fmt.Errorf("%s: %w", pm.Desc.FullName(), err)
			}
			svc.Methods = append(svc.Methods, m)
		}
		file.Services = append(file.Services, svc)
	}
	return nil
}

func (b *Builder) buildMethod(pm *protogen.Method, used map[string]int) (*Method, error) {
	m := &Method{
		Name:      string(pm.Desc.Name()),
		Comment:   string(pm.Comments.Leading),
		Input:     b.ir.LookupMessage(pm.Input.Desc.FullName()),
		Output:    b.ir.LookupMessage(pm.Output.Desc.FullName()),
		Streaming: pm.Desc.IsStreamingClient() || pm.Desc.IsStreamingServer(),
		Proto:     pm,
	}

	base := contract.LowerCamel(string(pm.Desc.Name()))

	if m.Streaming {
		if b.opts.Streaming == "error" {
			return nil, fmt.Errorf("streaming RPCs are not supported in v1 (streaming=error)")
		}
		m.SkipReason = "streaming RPC: not supported in v1"
		m.ClientName = uniqueName(base, used)
		return m, nil
	}

	rules, err := httprule.Rules(pm.Desc)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		if b.opts.StrictHTTP {
			return nil, fmt.Errorf("missing google.api.http annotation (strict_http=true)")
		}
		m.SkipReason = "no google.api.http annotation"
		m.ClientName = uniqueName(base, used)
		return m, nil
	}

	limit := len(rules)
	if b.opts.AdditionalBindings != "methods" {
		limit = 1
	}

	for i := 0; i < limit; i++ {
		rule := rules[i]
		name := base
		if i > 0 {
			name = fmt.Sprintf("%sBinding%d", base, i+1)
		}
		name = uniqueName(name, used)

		binding := &Binding{
			HTTPMethod:   rule.Method,
			Template:     rule.Template,
			ResponseBody: rule.ResponseBody,
			IsPrimary:    i == 0,
			ClientName:   name,
			BodyAll:      rule.Body.IsRoot(),
		}
		if !binding.BodyAll {
			binding.Body = rule.Body
		}

		// Resolve every access chain up front so templates only render strings.
		for _, v := range rule.Template.Variables() {
			acc, err := b.ResolveAccess(pm.Desc.Input(), v.FieldPath)
			if err != nil {
				return nil, err
			}
			binding.PathVariables = append(binding.PathVariables, &PathVariable{
				FieldPath: v.FieldPath,
				Access:    acc,
				MultiSeg:  v.MultiSeg,
				Literal:   fixedSubTemplate(v.SubSegments),
			})
		}
		if !binding.BodyAll && !binding.Body.Empty() {
			acc, err := b.ResolveAccess(pm.Desc.Input(), binding.Body)
			if err != nil {
				return nil, err
			}
			binding.BodyAccess = acc
		}
		if !binding.ResponseBody.Empty() {
			acc, err := b.ResolveAccess(pm.Desc.Output(), binding.ResponseBody)
			if err != nil {
				return nil, err
			}
			binding.ResponseBodyAccess = acc
		}

		leaves, err := httprule.QueryLeaves(
			pm.Desc.Input(), rule.Template.BoundPaths(), rule.Body, binding.BodyAll,
		)
		if err != nil {
			return nil, err
		}
		for _, leaf := range leaves {
			if leaf.SkipReason != "" {
				// The gateway cannot parse this leaf from a query parameter, so
				// emitting it would produce a runtime 400 on every call.
				continue
			}
			qf, err := b.buildQueryField(pm.Desc.Input(), leaf)
			if err != nil {
				return nil, err
			}
			binding.QueryFields = append(binding.QueryFields, qf)
		}

		m.Bindings = append(m.Bindings, binding)
	}

	m.ClientName = m.Bindings[0].ClientName
	return m, nil
}

func (b *Builder) buildQueryField(root protoreflect.MessageDescriptor, leaf httprule.Leaf) (*QueryField, error) {
	acc, err := b.ResolveAccess(root, leaf.Path)
	if err != nil {
		return nil, err
	}
	// The query key uses the emitted field names joined with dots, so it matches
	// the property names in the generated request type. The gateway resolves both
	// proto and JSON spellings, so either is safe; consistency with the types file
	// is what makes the generated code readable.
	key := strings.Join(acc.Hops, ".")
	return &QueryField{
		Path:       leaf.Path,
		Access:     acc,
		Key:        key,
		Leaf:       acc.Type,
		IsRepeated: leaf.Field.IsList(),
		IsMap:      leaf.Field.IsMap(),
	}, nil
}

// fixedSubTemplate returns the literal text of a sub-template with no wildcard,
// e.g. {name=shippers} -> "shippers". It returns "" when the value comes from the
// request, which is every template with "*" or "**".
func fixedSubTemplate(subs []string) string {
	if len(subs) == 0 {
		return ""
	}
	for _, s := range subs {
		if s == "*" || s == "**" {
			return ""
		}
	}
	return strings.Join(subs, "/")
}

// uniqueName keeps exported names unique inside one generated module, because
// every service of a file lands in the same file.
func uniqueName(name string, used map[string]int) string {
	used[name]++
	if used[name] == 1 {
		return name
	}
	return fmt.Sprintf("%s%d", name, used[name])
}
