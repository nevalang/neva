package analyzer

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
)

const commentTagsNote = "A doc comment that documents ports must document all inports and all outports."

func validateEntityComments(entityName string, entity *src.Entity) *compiler.Error {
	if entity.Comments == nil {
		return nil
	}

	hasPortTagComments := len(entity.Comments.Inports) > 0 || len(entity.Comments.Outports) > 0
	if !hasPortTagComments {
		return nil
	}

	owner := fmt.Sprintf("%s %#q", declarationNoun(entity.Kind), entityName)

	if !supportsPortCommentTags(entity.Kind) {
		return &compiler.Error{
			Message: fmt.Sprintf("doc comment of %s has `@inport` or `@outport` tags", owner),
			Note:    "Port tags describe ports, so only a component or an interface can have them.",
			Help:    []string{"remove the port tags from the comment"},
			Meta:    &entity.Comments.Meta,
		}
	}

	hasInportsComments := len(entity.Comments.Inports) > 0
	hasOutportsComments := len(entity.Comments.Outports) > 0
	if hasInportsComments != hasOutportsComments {
		entityIO := entityIOForComments(entity)
		if hasInportsComments {
			return &compiler.Error{
				Message: fmt.Sprintf("doc comment of %s has `@inport` tags but no `@outport` tags", owner),
				Note:    commentTagsNote,
				Help:    missingTagHelp("@outport", entityIO.Out),
				Meta:    &entity.Comments.Meta,
			}
		}
		return &compiler.Error{
			Message: fmt.Sprintf("doc comment of %s has `@outport` tags but no `@inport` tags", owner),
			Note:    commentTagsNote,
			Help:    missingTagHelp("@inport", entityIO.In),
			Meta:    &entity.Comments.Meta,
		}
	}

	if !hasInportsComments {
		return nil
	}

	entityIO := entityIOForComments(entity)

	if err := validateCommentPortsExist(owner, entity.Comments, entityIO); err != nil {
		return err
	}

	return validateCommentPortsAreComplete(owner, entity.Comments, entityIO)
}

// missingTagHelp suggests one tag line per undocumented port.
func missingTagHelp(tag string, ports map[string]src.Port) []string {
	names := slices.Sorted(maps.Keys(ports))
	help := make([]string, 0, len(names))
	for _, name := range names {
		help = append(help, fmt.Sprintf("add `// %s %s <description>` to the comment", tag, name))
	}
	return help
}

func supportsPortCommentTags(kind src.EntityKind) bool {
	switch kind {
	case src.InterfaceEntity, src.ComponentEntity:
		return true
	case src.ConstEntity, src.TypeEntity:
		return false
	default:
		panic("unknown entity kind")
	}
}

func entityIOForComments(entity *src.Entity) *src.IO {
	switch entity.Kind {
	case src.InterfaceEntity:
		return &entity.Interface.IO
	case src.ComponentEntity:
		if len(entity.Component) == 0 {
			panic("component entity has no component versions")
		}
		return &entity.Component[0].IO
	case src.ConstEntity, src.TypeEntity:
		panic("unexpected entity kind for port comment tags")
	default:
		panic("unknown entity kind")
	}
}

func validateCommentPortsExist(owner string, comments *src.Comments, entityIO *src.IO) *compiler.Error {
	for _, portName := range slices.Sorted(maps.Keys(comments.Inports)) {
		if _, ok := entityIO.In[portName]; !ok {
			return unknownPortTagError(owner, "inport", portName, entityIO.In, comments)
		}
	}

	for _, portName := range slices.Sorted(maps.Keys(comments.Outports)) {
		if _, ok := entityIO.Out[portName]; !ok {
			return unknownPortTagError(owner, "outport", portName, entityIO.Out, comments)
		}
	}

	return nil
}

func unknownPortTagError(
	owner, portKind, portName string,
	ports map[string]src.Port,
	comments *src.Comments,
) *compiler.Error {
	err := &compiler.Error{
		Message: fmt.Sprintf("`@%s %s` documents an %s that %s doesn't have", portKind, portName, portKind, owner),
		Note:    fmt.Sprintf("An `@%s` tag must name one of the %ss of the documented entity.", portKind, portKind),
		// Tags have no location of their own, so this points at the whole comment.
		Meta: &comments.Meta,
	}
	for _, name := range slices.Sorted(maps.Keys(ports)) {
		err.Help = append(err.Help, fmt.Sprintf("document the existing %s: `@%s %s`", portKind, portKind, name))
	}
	return err
}

func validateCommentPortsAreComplete(owner string, comments *src.Comments, entityIO *src.IO) *compiler.Error {
	for _, portName := range slices.Sorted(maps.Keys(entityIO.In)) {
		if _, ok := comments.Inports[portName]; ok {
			continue
		}

		return undocumentedPortError(owner, "inport", portName, ptr(entityIO.In[portName]))
	}

	for _, portName := range slices.Sorted(maps.Keys(entityIO.Out)) {
		if _, ok := comments.Outports[portName]; ok {
			continue
		}

		return undocumentedPortError(owner, "outport", portName, ptr(entityIO.Out[portName]))
	}

	return nil
}

func undocumentedPortError(owner, portKind, portName string, port *src.Port) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("%s %#q of %s has no %#q tag", portKind, portName, owner, "@"+portKind),
		Note:    commentTagsNote,
		Help:    []string{fmt.Sprintf("add `// @%s %s <description>` to the comment", portKind, portName)},
		Meta:    &port.Meta,
	}
}

func ptr[T any](v T) *T { return &v }
