package analyzer

import (
	"fmt"
	"sort"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// mainComponentName is the executable entry point. Any package may become the
// main package of a build, and library-mode analysis (interop builds, tooling)
// does not know which one it is, so a private Main is always a root.
const mainComponentName = "Main"

type nameSet map[string]struct{}

// validateUnused rejects unused imports and unused private entities in a package.
//
// A private entity is used when another entity of the same package refers to
// it directly; references from the entity itself do not count. An import is
// used when the file that declares it refers to its alias. The first problem
// by file name and source position is reported so diagnostics are stable.
func validateUnused(pkg src.Package) *compiler.Error {
	fileNames := make([]string, 0, len(pkg))
	for fileName := range pkg {
		fileNames = append(fileNames, fileName)
	}
	sort.Strings(fileNames)

	usedEntities, usedImports := collectPackageRefs(pkg)

	var first *unusedProblem
	for _, fileName := range fileNames {
		file := pkg[fileName]
		problems := fileUnusedProblems(fileName, &file, usedEntities, usedImports[fileName])
		for i := range problems {
			if first == nil || problems[i].before(first) {
				first = &problems[i]
			}
		}
	}

	if first == nil {
		return nil
	}

	return &compiler.Error{
		Message: first.message,
		Note:    first.note,
		Help:    first.help,
		Meta:    &first.meta,
	}
}

// collectPackageRefs returns the local entities referred to by other entities
// of the package and, per file, the import aliases that the file refers to.
func collectPackageRefs(pkg src.Package) (nameSet, map[string]nameSet) {
	localEntities := nameSet{}
	for fileName := range pkg {
		for entityName := range pkg[fileName].Entities {
			localEntities[entityName] = struct{}{}
		}
	}

	usedEntities := make(nameSet, len(localEntities))
	usedImports := make(map[string]nameSet, len(pkg))
	for fileName := range pkg {
		file := pkg[fileName]
		usedImports[fileName] = make(nameSet, len(file.Imports))
		for entityName := range file.Entities {
			entity := file.Entities[entityName]
			collector := entityRefCollector{
				localEntities: localEntities,
				self:          entityName,
				entities:      usedEntities,
				imports:       usedImports[fileName],
			}
			collector.entity(&entity)
		}
	}

	return usedEntities, usedImports
}

// fileUnusedProblems lists unused imports and unused private entities declared in a file.
func fileUnusedProblems(
	fileName string,
	file *src.File,
	usedEntities nameSet,
	usedImports nameSet,
) []unusedProblem {
	var problems []unusedProblem

	for alias := range file.Imports {
		if _, ok := usedImports[alias]; ok {
			continue
		}
		problems = append(problems, unusedProblem{
			fileName: fileName,
			meta:     file.Imports[alias].Meta,
			message:  fmt.Sprintf("import %#q is never used", alias),
			help:     []string{"remove it"},
		})
	}

	for entityName := range file.Entities {
		entity := file.Entities[entityName]
		if entity.IsPublic {
			continue
		}
		if entity.Kind == src.ComponentEntity && entityName == mainComponentName {
			continue
		}
		if _, ok := usedEntities[entityName]; ok {
			continue
		}
		problems = append(problems, unusedEntityProblem(fileName, &entity, entityName))
	}

	return problems
}

type unusedProblem struct {
	fileName string
	message  string
	note     string
	help     []string
	meta     core.Meta
}

func (p *unusedProblem) before(other *unusedProblem) bool {
	if p.fileName != other.fileName {
		return p.fileName < other.fileName
	}
	if p.meta.Start.Line != other.meta.Start.Line {
		return p.meta.Start.Line < other.meta.Start.Line
	}
	if p.meta.Start.Column != other.meta.Start.Column {
		return p.meta.Start.Column < other.meta.Start.Column
	}
	return p.message < other.message
}

func unusedEntityProblem(fileName string, entity *src.Entity, name string) unusedProblem {
	var kindName, keyword string
	switch entity.Kind {
	case src.TypeEntity:
		kindName, keyword = "type", "type"
	case src.ConstEntity:
		kindName, keyword = "constant", "const"
	case src.InterfaceEntity:
		kindName, keyword = "interface", "interface"
	case src.ComponentEntity:
		kindName, keyword = "component", "def"
	}
	return unusedProblem{
		fileName: fileName,
		meta:     *entity.Meta(),
		message:  fmt.Sprintf("private %s %#q is never used", kindName, name),
		note:     "Every entity without `pub` must be used in its own package.",
		help: []string{
			fmt.Sprintf("export it: `pub %s %s`", keyword, name),
			"remove it",
		},
	}
}

// entityRefCollector records the package entities and import aliases that one
// entity refers to. It follows the lookup rules of src.Scope: an unqualified
// name means a local entity when the package declares it (and a builtin
// otherwise), and a qualified name goes through the file's import alias.
type entityRefCollector struct {
	localEntities nameSet
	entities      nameSet
	imports       nameSet
	self          string
}

// typeParams holds the names of type parameters in scope. An unqualified type
// reference to one of them is not an entity reference.
type typeParams = nameSet

func newTypeParams(params []ts.Param) typeParams {
	result := make(typeParams, len(params))
	for i := range params {
		result[params[i].Name] = struct{}{}
	}
	return result
}

func (c entityRefCollector) entity(entity *src.Entity) {
	switch entity.Kind {
	case src.TypeEntity:
		params := newTypeParams(entity.Type.Params)
		c.params(entity.Type.Params, params)
		if entity.Type.BodyExpr != nil {
			c.typeExpr(entity.Type.BodyExpr, params)
		}
	case src.ConstEntity:
		c.constant(&entity.Const, nil)
	case src.InterfaceEntity:
		c.iface(&entity.Interface)
	case src.ComponentEntity:
		for i := range entity.Component {
			c.component(&entity.Component[i])
		}
	}
}

func (c entityRefCollector) iface(iface *src.Interface) typeParams {
	params := newTypeParams(iface.TypeParams.Params)
	c.params(iface.TypeParams.Params, params)
	for name := range iface.IO.In {
		port := iface.IO.In[name]
		c.typeExpr(&port.TypeExpr, params)
	}
	for name := range iface.IO.Out {
		port := iface.IO.Out[name]
		c.typeExpr(&port.TypeExpr, params)
	}
	return params
}

func (c entityRefCollector) component(component *src.Component) {
	params := c.iface(&component.Interface)
	c.directives(component.Directives, params)
	for name := range component.Nodes {
		node := component.Nodes[name]
		c.node(&node, params)
	}
	for i := range component.Net {
		c.connection(&component.Net[i], params)
	}
}

func (c entityRefCollector) node(node *src.Node, params typeParams) {
	c.ref(&node.EntityRef)
	c.directives(node.Directives, params)
	for i := range node.TypeArgs {
		c.typeExpr(&node.TypeArgs[i], params)
	}
	for name := range node.DIArgs {
		diArg := node.DIArgs[name]
		c.node(&diArg, params)
	}
}

func (c entityRefCollector) directives(directives src.Directives, params typeParams) {
	for i := range directives {
		directive := &directives[i]
		if directive.Bind != nil {
			c.ref(&directive.Bind.ConstRef)
		}
		if directive.BindType != nil {
			c.typeExpr(&directive.BindType.TypeExpr, params)
		}
	}
}

func (c entityRefCollector) connection(conn *src.Connection, params typeParams) {
	for i := range conn.Senders {
		if conn.Senders[i].Const != nil {
			c.constant(conn.Senders[i].Const, params)
		}
	}
	for i := range conn.Receivers {
		if conn.Receivers[i].ChainedConnection != nil {
			c.connection(conn.Receivers[i].ChainedConnection, params)
		}
	}
}

func (c entityRefCollector) constant(constant *src.Const, params typeParams) {
	c.typeExpr(&constant.TypeExpr, params)
	c.constValue(&constant.Value, params)
}

func (c entityRefCollector) constValue(value *src.ConstValue, params typeParams) {
	if value.Ref != nil {
		c.ref(value.Ref)
	}

	msg := value.Message
	if msg == nil {
		return
	}
	for key := range msg.DictOrStruct {
		item := msg.DictOrStruct[key]
		c.constValue(&item, params)
	}
	for i := range msg.List {
		c.constValue(&msg.List[i], params)
	}
	if msg.Union != nil {
		c.typeRef(&msg.Union.EntityRef, params)
		for i := range msg.Union.TypeArgs {
			c.typeExpr(&msg.Union.TypeArgs[i], params)
		}
		if msg.Union.Data != nil {
			c.constValue(msg.Union.Data, params)
		}
	}
}

func (c entityRefCollector) params(params []ts.Param, scope typeParams) {
	for i := range params {
		c.typeExpr(&params[i].Constr, scope)
	}
}

func (c entityRefCollector) typeExpr(expr *ts.Expr, params typeParams) {
	if expr.Inst != nil {
		c.typeRef(&expr.Inst.Ref, params)
		for i := range expr.Inst.Args {
			c.typeExpr(&expr.Inst.Args[i], params)
		}
	}
	if expr.Lit != nil {
		for name := range expr.Lit.Struct {
			field := expr.Lit.Struct[name]
			c.typeExpr(&field, params)
		}
		for _, member := range expr.Lit.Union {
			if member != nil {
				c.typeExpr(member, params)
			}
		}
	}
}

func (c entityRefCollector) typeRef(ref *core.EntityRef, params typeParams) {
	if ref.Pkg == "" {
		if _, ok := params[ref.Name]; ok {
			return
		}
	}
	c.ref(ref)
}

func (c entityRefCollector) ref(ref *core.EntityRef) {
	if ref.Pkg != "" {
		c.imports[ref.Pkg] = struct{}{}
		return
	}
	if ref.Name == c.self {
		return
	}
	if _, ok := c.localEntities[ref.Name]; ok {
		c.entities[ref.Name] = struct{}{}
	}
}
