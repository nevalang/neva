// This package defines source code entities - abstractions that end-user (a programmer) operates on.
// For convenience these structures have json tags. This is not clean architecture but it's very handy for LSP.
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
package ast

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nevalang/neva/pkg/core"
	ts "github.com/nevalang/neva/pkg/typesystem"
)

// Build represents all the information in source code, that must be compiled.
// User usually don't interacts with this abstraction, but it's important for compiler.
//

type Build struct {
	Modules     map[core.ModuleRef]Module `json:"modules,omitempty"`
	EntryModRef core.ModuleRef            `json:"entryModRef"`
}

// Module is unit of distribution.
type Module struct {
	Packages map[string]Package `json:"packages,omitempty"`
	Manifest ModuleManifest     `json:"manifest"`
}

//nolint:gocritic,nonamedreturns // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (mod Module) Entity(entityRef core.EntityRef) (entity Entity, filename string, err error) {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	pkg, ok := mod.Packages[entityRef.Pkg]
	if !ok {
		return Entity{}, "", &LookupError{Kind: LookupUnknownPackage, Name: entityRef.Pkg}
	}

	entity, filename, ok = pkg.Entity(entityRef.Name)
	if !ok {
		return Entity{}, "", &LookupError{
			Kind:       LookupUnknownEntity,
			Name:       entityRef.Name,
			Candidates: sortCandidates(pkg.candidates(true)),
		}
	}

	return entity, filename, nil
}

type ModuleManifest struct {
	Deps            map[string]core.ModuleRef `json:"deps,omitempty" yaml:"deps,omitempty"`
	LanguageVersion string                    `json:"neva,omitempty" yaml:"neva,omitempty"`
}

type Package map[string]File

// Just like program's Entity
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
//nolint:nonamedreturns // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (p Package) Entity(entityName string) (entity Entity, filename string, ok bool) { //nolint:lll,nonamedreturns // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for fileName, file := range p {
		entity, ok := file.Entities[entityName]
		if ok {
			return entity, fileName, true
		}
	}
	return Entity{}, "", false
}

//nolint:govet // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
type EntitiesResult struct {
	Entity     Entity
	EntityName string
	FileName   string
}

// Entities iterates over all entities in the package using the range-func protocol.
// Order is deterministic: files by name, entities within a file by source position
// (line, then column) and then by name.
func (pkg Package) Entities() func(func(EntitiesResult) bool) {
	return func(yield func(EntitiesResult) bool) {
		for _, fileName := range slices.Sorted(maps.Keys(pkg)) {
			file := pkg[fileName]
			entityNames := slices.Sorted(maps.Keys(file.Entities))
			// stable on top of name order: position first, name as tie-breaker
			slices.SortStableFunc(entityNames, func(a, b string) int {
				ea, eb := file.Entities[a], file.Entities[b]
				return cmp.Or(
					cmp.Compare(ea.startPosition().Line, eb.startPosition().Line),
					cmp.Compare(ea.startPosition().Column, eb.startPosition().Column),
				)
			})
			for _, entityName := range entityNames {
				entity := file.Entities[entityName]
				if !yield(EntitiesResult{
					EntityName: entityName,
					FileName:   fileName,
					Entity:     entity,
				}) {
					return
				}
			}
		}
	}
}

type File struct {
	Imports  map[string]Import `json:"imports,omitempty"`
	Entities map[string]Entity `json:"entities,omitempty"`
}

type Import struct {
	Module  string    `json:"moduleName,omitempty"`
	Package string    `json:"pkgName,omitempty"`
	Meta    core.Meta `json:"meta"`
}

//nolint:govet // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
type Entity struct {
	Type      ts.Def      `json:"type"`
	Component []Component `json:"component,omitempty"`
	Interface Interface   `json:"interface"`
	Const     Const       `json:"const"`
	Comments  *Comments   `json:"comments,omitempty"`
	Kind      EntityKind  `json:"kind,omitempty"`
	IsPublic  bool        `json:"exported,omitempty"`
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (e Entity) Meta() *core.Meta {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	m := core.Meta{}
	switch e.Kind {
	case ConstEntity:
		m = e.Const.Meta
	case TypeEntity:
		m = e.Type.Meta
	case InterfaceEntity:
		m = e.Interface.Meta
	case ComponentEntity:
		m = e.Component[0].Meta // Overloaded components are usually defined in the same file.
	}
	return &m
}

// startPosition is a panic-free way to get source position for ordering.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (e Entity) startPosition() core.Position {
	if e.Kind == ComponentEntity && len(e.Component) == 0 {
		return core.Position{}
	}
	return e.Meta().Start
}

type EntityKind string

const (
	ComponentEntity EntityKind = "component_entity"
	ConstEntity     EntityKind = "const_entity"
	TypeEntity      EntityKind = "type_entity"
	InterfaceEntity EntityKind = "interface_entity"
)

// Component is unit of computation.
//

type Component struct {
	Directives Directives      `json:"directives,omitempty"`
	Nodes      map[string]Node `json:"nodes,omitempty"`
	Net        []Connection    `json:"net,omitempty"`
	Interface  `json:"interface"`
	Meta       core.Meta `json:"meta"`
}

// DirectiveKind identifies a compiler directive understood by the parser.
type DirectiveKind string

const (
	DirectiveKindExtern    DirectiveKind = "extern"
	DirectiveKindBind      DirectiveKind = "bind"
	DirectiveKindAutoports DirectiveKind = "autoports"
	DirectiveKindBindType  DirectiveKind = "bind_type"
)

// Directive is a typed compiler instruction. Exactly one variant must be set.
type Directive struct {
	Extern    *ExternDirective    `json:"extern,omitempty"`
	Bind      *BindDirective      `json:"bind,omitempty"`
	Autoports *AutoportsDirective `json:"autoports,omitempty"`
	BindType  *BindTypeDirective  `json:"bindType,omitempty"`
	Meta      core.Meta           `json:"meta"`
}

// ExternDirective names a runtime-function registry entry.
type ExternDirective struct {
	Ref string `json:"ref"`
}

// BindDirective identifies the constant bound to a node.
type BindDirective struct {
	ConstRef core.EntityRef `json:"constRef"`
}

// AutoportsDirective requests ports derived from a component type argument.
type AutoportsDirective struct{}

// BindTypeDirective carries a source-level type expression for later resolution.
type BindTypeDirective struct {
	TypeExpr ts.Expr `json:"typeExpr"`
}

// Directives preserves source order and duplicate directives for analysis.
type Directives []Directive

// Kind returns the kind of the populated directive variant.
func (d *Directive) Kind() DirectiveKind {
	switch {
	case d.Extern != nil:
		return DirectiveKindExtern
	case d.Bind != nil:
		return DirectiveKindBind
	case d.Autoports != nil:
		return DirectiveKindAutoports
	case d.BindType != nil:
		return DirectiveKindBindType
	default:
		return ""
	}
}

// Find returns the first directive with the requested kind.
func (d Directives) Find(kind DirectiveKind) (Directive, bool) {
	for i := range d {
		if d[i].Kind() == kind {
			return d[i], true
		}
	}

	return Directive{}, false
}

// Has reports whether a directive of the requested kind is present.
func (d Directives) Has(kind DirectiveKind) bool {
	_, ok := d.Find(kind)
	return ok
}

// NewBindDirective constructs a compiler-generated #bind directive.
func NewBindDirective(ref *core.EntityRef) Directive {
	return Directive{
		Bind: &BindDirective{
			ConstRef: *ref,
		},
	}
}

// Interface describes abstract component.
type Interface struct {
	TypeParams TypeParams `json:"typeParams"`
	IO         IO         `json:"io"`
	Meta       core.Meta  `json:"meta"`
}

// TODO should we use it to typesystem package?
//

type TypeParams struct {
	Params []ts.Param `json:"params,omitempty"`
	Meta   core.Meta  `json:"meta"`
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (t TypeParams) ToFrame() map[string]ts.Def {
	frame := make(map[string]ts.Def, len(t.Params))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, param := range t.Params {
		frame[param.Name] = ts.Def{
			BodyExpr: &param.Constr,
			Meta:     param.Constr.Meta,
		}
	}
	return frame
}

func (t TypeParams) String() string {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var s strings.Builder
	s.WriteString("<")
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, param := range t.Params {
		s.WriteString(param.Name + " " + param.Constr.String())
		if i < len(t.Params)-1 {
			s.WriteString(", ")
		}
	}
	return s.String() + ">"
}

type Node struct {
	Directives    Directives      `json:"directives,omitempty"`
	DIArgs        map[string]Node `json:"diArgs,omitempty"`
	OverloadIndex *int            `json:"overloadIndex,omitempty"`
	TypeArgs      TypeArgs        `json:"typeArgs,omitempty"`
	EntityRef     core.EntityRef  `json:"entityRef"`
	Meta          core.Meta       `json:"meta"`
	ErrGuard      bool            `json:"errGuard,omitempty"`
}

const MissingNodeNamePrefix = "__missing_node_name__"

func MissingNodeName(index int) string {
	return fmt.Sprintf("%s%d", MissingNodeNamePrefix, index)
}

func (n Node) String() string {
	return fmt.Sprintf("%v%v", n.EntityRef.String(), n.TypeArgs.String())
}

type TypeArgs []ts.Expr

func (t TypeArgs) String() string {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var s strings.Builder
	s.WriteString("<")
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, arg := range t {
		s.WriteString(arg.String())
		if i < len(t)-1 {
			s.WriteString(" , ")
		}
	}
	return s.String() + ">"
}

// Const represents abstraction that allow to define reusable message value.
type Const struct {
	TypeExpr ts.Expr    `json:"typeExpr"`
	Value    ConstValue `json:"value"`
	Meta     core.Meta  `json:"meta"`
}

type ConstValue struct {
	Ref     *core.EntityRef `json:"ref,omitempty"`
	Message *MsgLiteral     `json:"message,omitempty"`
	Meta    core.Meta       `json:"meta"`
}

// String prints a value in constant declarations and composite literals.
func (c ConstValue) String() string {
	if c.Ref != nil {
		return c.Ref.String()
	}
	if c.Message == nil {
		return "missing value"
	}
	if c.Message.Meta.Text != "" {
		return c.Message.Meta.Text
	}
	return c.Message.String()
}

type MsgLiteral struct {
	Bool         *bool                 `json:"bool,omitempty"`
	Int          *int                  `json:"int,omitempty"`
	Float        *float64              `json:"float,omitempty"`
	Str          *string               `json:"str,omitempty"`
	DictOrStruct map[string]ConstValue `json:"dict,omitempty"`
	Union        *UnionLiteral         `json:"union,omitempty"`
	List         []ConstValue          `json:"vec,omitempty"`
	Meta         core.Meta             `json:"meta"`
}

type UnionLiteral struct {
	EntityRef core.EntityRef `json:"entityRef"`
	TypeArgs  TypeArgs       `json:"typeArgs,omitempty"`
	Tag       string         `json:"tag,omitempty"`
	Data      *ConstValue    `json:"data,omitempty"`
	Meta      core.Meta      `json:"meta"`
}

// String prints a literal in Neva source syntax.
func (m MsgLiteral) String() string {
	switch {
	case m.Bool != nil:
		return strconv.FormatBool(*m.Bool)
	case m.Int != nil:
		return strconv.Itoa(*m.Int)
	case m.Float != nil:
		text := strconv.FormatFloat(*m.Float, 'f', -1, 64)
		if !strings.Contains(text, ".") {
			text += ".0"
		}
		return text
	case m.Str != nil:
		return "'" + strings.ReplaceAll(*m.Str, "\n", "\\n") + "'"
	case m.List != nil:
		items := make([]string, len(m.List))
		for i := range m.List {
			items[i] = m.List[i].String()
		}
		return "[" + strings.Join(items, ", ") + "]"
	case m.DictOrStruct != nil:
		if len(m.DictOrStruct) == 0 {
			return "{}"
		}
		fields := make([]string, 0, len(m.DictOrStruct))
		for _, key := range slices.Sorted(maps.Keys(m.DictOrStruct)) {
			fields = append(fields, key+": "+m.DictOrStruct[key].String())
		}
		return "{ " + strings.Join(fields, ", ") + " }"
	case m.Union != nil:
		return m.Union.String()
	}
	return "message"
}

// String prints a union tag and its optional payload in Neva source syntax.
func (u UnionLiteral) String() string {
	text := u.EntityRef.String()
	if len(u.TypeArgs) > 0 {
		text += u.TypeArgs.String()
	}
	text += "::" + u.Tag
	if u.Data != nil {
		text += "(" + u.Data.String() + ")"
	}
	return text
}

type IO struct {
	In   map[string]Port `json:"in,omitempty"`
	Out  map[string]Port `json:"out,omitempty"`
	Meta core.Meta       `json:"meta"`
}

type Port struct {
	TypeExpr ts.Expr   `json:"typeExpr"`
	Meta     core.Meta `json:"meta"`
	Order    int       `json:"order"`
	IsArray  bool      `json:"isArray,omitempty"`
}

type Connection struct {
	Senders   []ConnectionSender   `json:"sender,omitempty"`
	Receivers []ConnectionReceiver `json:"receiver,omitempty"`
	Meta      core.Meta            `json:"meta"`
}

type ConnectionReceiver struct {
	PortAddr          *PortAddr   `json:"portAddr,omitempty"`
	ChainedConnection *Connection `json:"chainedConnection,omitempty"`
	Meta              core.Meta   `json:"meta"`
}

type ConnectionSender struct {
	PortAddr       *PortAddr `json:"portAddr,omitempty"`
	Const          *Const    `json:"const,omitempty"`
	StructSelector []string  `json:"selector,omitempty"`
	Meta           core.Meta `json:"meta"`
}

// String prints the form of a sender used inside a Neva network.
func (s ConnectionSender) String() string {
	var result strings.Builder
	switch {
	case s.Const != nil:
		if s.Const.Value.Ref != nil {
			result.WriteByte('$')
		}
		result.WriteString(s.Const.Value.String())
	case s.PortAddr != nil:
		result.WriteString(s.PortAddr.String())
	}
	for _, selector := range s.StructSelector {
		result.WriteByte('.')
		result.WriteString(selector)
	}
	return result.String()
}

type PortAddr struct {
	Node string    `json:"node,omitempty"`
	Port string    `json:"port,omitempty"`
	Idx  *uint8    `json:"idx,omitempty"` // TODO use bool flag instead of pointer to avoid problems with equality
	Meta core.Meta `json:"meta"`
}

const ArrayBypassIdx uint8 = 255

func IsArrayBypassIdx(idx *uint8) bool {
	return idx != nil && *idx == ArrayBypassIdx
}

func IsArrayBypassPortAddr(addr *PortAddr) bool {
	return addr != nil && IsArrayBypassIdx(addr.Idx)
}

// String prints an address as written in a Neva network.
func (p PortAddr) String() string {
	var text strings.Builder
	if p.Node != "in" && p.Node != "out" {
		text.WriteString(p.Node)
	}
	if p.Port != "" {
		text.WriteByte(':')
		text.WriteString(p.Port)
	}
	if p.Idx != nil {
		text.WriteByte('[')
		if IsArrayBypassIdx(p.Idx) {
			text.WriteByte('*')
		} else {
			text.WriteString(strconv.Itoa(int(*p.Idx)))
		}
		text.WriteByte(']')
	}
	if text.Len() == 0 {
		return "invalid port addr"
	}
	return text.String()
}

// InteropableComponent describes a component that can be exported to go.
type InteropableComponent struct {
	Name      string
	Component Component
}

// GetInteropableComponents finds all public components in the package
// that have exactly one inport and one outport (valid for go interop).
// components that don't meet this criteria are silently ignored.
func (pkg Package) GetInteropableComponents() []InteropableComponent {
	totalEntities := 0
	for file := range pkg {
		totalEntities += len(pkg[file].Entities)
	}
	result := make([]InteropableComponent, 0, totalEntities)

	for res := range pkg.Entities() {
		if !res.Entity.IsPublic {
			continue
		}

		if res.Entity.Kind != ComponentEntity {
			continue
		}

		// skip overloaded components (they have multiple versions)
		if len(res.Entity.Component) != 1 {
			continue
		}

		comp := res.Entity.Component[0]

		result = append(result, InteropableComponent{
			Name:      res.EntityName,
			Component: comp,
		})
	}

	return result
}
