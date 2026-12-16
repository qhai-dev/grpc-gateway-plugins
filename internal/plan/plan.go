// Package plan turns the resolved proto model into per-file rendering plans.
//
// A FilePlan answers every question a renderer would otherwise discover while
// writing TypeScript: which declarations the file has, which fixed helpers and
// imports it needs, which names those helpers reserve, and how each query
// field and path segment is encoded. The renderer consumes the plan and only
// produces text.
package plan

import (
	"fmt"

	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/codegen"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/config"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/model"
	"github.com/qhai-dev/protoc-gen-grpc-gateway-typescript/internal/naming"
)

// Plan is the complete rendering plan for one CodeGeneratorRequest.
type Plan struct {
	Files []*FilePlan
}

// FilePlan is the rendering plan for one proto file.
type FilePlan struct {
	Model      *model.File
	ProtoPath  string
	OutputFile string

	// Helpers lists the fixed helpers the file needs, in emission order.
	Helpers []codegen.HelperKind
	// Imports lists the namespace imports the file needs, in first-use order.
	Imports []ImportSpec
	// Services describes the client declarations to render.
	Services []*ServicePlan

	importsByProto map[string]ImportSpec
	reserved       map[string]bool
}

// ImportSpec is one namespace import and the alias it must use.
type ImportSpec struct {
	ProtoPath string
	Module    string
	Alias     string
}

// ServicePlan is one service's client declarations.
type ServicePlan struct {
	Name        string
	Comment     string
	FactoryName string
	Methods     []*MethodPlan
}

// MethodPlan is one RPC and the bindings that will be rendered for it.
type MethodPlan struct {
	Name       string
	Comment    string
	ClientName string
	SkipReason string

	Input  *model.Message
	Output *model.Message

	Streaming bool
	Bindings  []*BindingPlan
}

// BindingPlan is one HTTP binding with every rendering decision resolved.
type BindingPlan struct {
	ClientName string
	HTTPMethod string
	Verb       string
	IsPrimary  bool

	BodyAll            bool
	BodyAccess         *model.Access
	ResponseBodyAccess *model.Access

	Segments      []model.BindingSegment
	PathVariables []*model.PathVariable
	QueryFields   []*QueryFieldPlan
}

// QueryFieldPlan is one query parameter with its encoding resolved.
type QueryFieldPlan struct {
	Key        string
	Access     *model.Access
	IsRepeated bool
	IsMap      bool
	Encode     codegen.QueryEncode
}

// Build computes the rendering plan for every generated file in m.
func Build(m *model.Model, cfg *config.Options) (*Plan, error) {
	out := &Plan{}
	for _, f := range m.Files {
		fp, err := buildFile(f, cfg)
		if err != nil {
			return nil, err
		}
		out.Files = append(out.Files, fp)
	}
	return out, nil
}

func buildFile(f *model.File, cfg *config.Options) (*FilePlan, error) {
	fp := &FilePlan{
		Model:          f,
		ProtoPath:      f.ProtoPath,
		OutputFile:     naming.OutputFile(f.ProtoPath),
		importsByProto: map[string]ImportSpec{},
	}

	services, transport, multiSeg, err := buildServices(f, cfg)
	if err != nil {
		return nil, err
	}
	fp.Services = services

	collector := &collector{
		cfg:     cfg,
		source:  f.ProtoPath,
		fp:      fp,
		imports: codegen.NewImportSet(),
	}
	if err := collector.collectFile(f); err != nil {
		return nil, err
	}

	if collector.jsonValue {
		fp.Helpers = append(fp.Helpers, codegen.HelperJSONValue)
	}
	if transport && cfg.ClientStyle != "none" {
		fp.Helpers = append(fp.Helpers, codegen.HelperTransportContract)
	}
	if multiSeg {
		fp.Helpers = append(fp.Helpers, codegen.HelperEncodePathSegments)
	}

	fp.reserved = map[string]bool{}
	for _, kind := range fp.Helpers {
		for _, name := range codegen.HelperSpecFor(kind).ReservedNames() {
			fp.reserved[name] = true
		}
	}
	return fp, nil
}

// buildServices resolves every binding into a rendering plan and reports the
// client-wide helper needs: whether any binding exists and whether any path
// variable spans multiple segments.
func buildServices(f *model.File, cfg *config.Options) ([]*ServicePlan, bool, bool, error) {
	var out []*ServicePlan
	transport := false
	multiSeg := false

	for _, svc := range f.Services {
		sp := &ServicePlan{
			Name:        svc.Name,
			Comment:     svc.Comment,
			FactoryName: svc.FactoryName,
		}
		for _, m := range svc.Methods {
			mp := &MethodPlan{
				Name:       m.Name,
				Comment:    m.Comment,
				ClientName: m.ClientName,
				SkipReason: m.SkipReason,
				Input:      m.Input,
				Output:     m.Output,
				Streaming:  m.Streaming,
			}
			for _, b := range m.Bindings {
				transport = true
				bp := &BindingPlan{
					ClientName:         b.ClientName,
					HTTPMethod:         b.HTTPMethod,
					Verb:               b.Template.Verb,
					IsPrimary:          b.IsPrimary,
					BodyAll:            b.BodyAll,
					BodyAccess:         b.BodyAccess,
					ResponseBodyAccess: b.ResponseBodyAccess,
					Segments:           b.Segments,
					PathVariables:      b.PathVariables,
				}
				for _, seg := range b.Segments {
					if seg.Variable != nil && seg.Variable.Literal == "" && seg.Variable.MultiSeg {
						multiSeg = true
					}
				}
				for _, qf := range b.QueryFields {
					leaf := qf.Leaf
					if qf.IsMap && leaf != nil {
						leaf = leaf.MapValue
					}
					if leaf == nil {
						return nil, false, false, fmt.Errorf(
							"%s: %s.%s: query field %q has no resolved type",
							f.ProtoPath, svc.Name, m.Name, qf.Key,
						)
					}
					bp.QueryFields = append(bp.QueryFields, &QueryFieldPlan{
						Key:        qf.Key,
						Access:     qf.Access,
						IsRepeated: qf.IsRepeated,
						IsMap:      qf.IsMap,
						Encode:     queryEncode(leaf),
					})
				}
				mp.Bindings = append(mp.Bindings, bp)
			}
			sp.Methods = append(sp.Methods, mp)
		}
		out = append(out, sp)
	}
	return out, transport, multiSeg, nil
}

// queryEncode picks the conversion for one query value. JSON types are objects
// in TypeScript, and String() would send "[object Object]"; the gateway parses
// those as JSON. Every other leaf is a scalar or a WKT that protojson
// represents as a string.
func queryEncode(t *model.Type) codegen.QueryEncode {
	if t.Kind == model.KindAny ||
		t.WKT == model.WKTStruct || t.WKT == model.WKTValue || t.WKT == model.WKTListValue {
		return codegen.QueryEncodeJSON
	}
	return codegen.QueryEncodeString
}

// HasHelper reports whether the file needs a fixed helper.
func (f *FilePlan) HasHelper(kind codegen.HelperKind) bool {
	for _, h := range f.Helpers {
		if h == kind {
			return true
		}
	}
	return false
}

// ReservedNames lists every identifier declared by the file's helpers.
func (f *FilePlan) ReservedNames() map[string]bool { return f.reserved }

// AliasFor returns the namespace alias assigned to an imported proto file.
func (f *FilePlan) AliasFor(protoPath string) (string, bool) {
	imp, ok := f.importsByProto[protoPath]
	if !ok {
		return "", false
	}
	return imp.Alias, true
}
