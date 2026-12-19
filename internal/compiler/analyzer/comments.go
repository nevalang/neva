package analyzer

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
)

const commentTagsNote = "A doc comment that documents ports must document all inports and all outports."

// unnamedPortTag is how a port tag refers to the single unnamed port of a side.
const unnamedPortTag = "_"

func validateEntityComments(entityName string, entity *src.Entity) *compiler.Error {
	comments := entity.Comments
	if comments == nil || len(comments.Inports) == 0 && len(comments.Outports) == 0 {
		return nil
	}

	owner := fmt.Sprintf("%s %#q", declarationNoun(entity.Kind), entityName)

	if !supportsPortCommentTags(entity.Kind) {
		first := slices.Concat(comments.Inports, comments.Outports)[0]
		return &compiler.Error{
			Message: fmt.Sprintf("doc comment of %s has `@inport` or `@outport` tags", owner),
			Note:    "Port tags describe ports, so only a component or an interface can have them.",
			Help:    []string{"remove the port tags from the comment"},
			Meta:    &first.Meta,
		}
	}

	entityIO := entityIOForComments(entity)

	if len(comments.Inports) == 0 {
		return &compiler.Error{
			Message: fmt.Sprintf("doc comment of %s has `@outport` tags but no `@inport` tags", owner),
			Note:    commentTagsNote,
			Help:    missingTagHelp("inport", entityIO.In),
			Meta:    &comments.Meta,
		}
	}
	if len(comments.Outports) == 0 {
		return &compiler.Error{
			Message: fmt.Sprintf("doc comment of %s has `@inport` tags but no `@outport` tags", owner),
			Note:    commentTagsNote,
			Help:    missingTagHelp("outport", entityIO.Out),
			Meta:    &comments.Meta,
		}
	}

	if err := validatePortTags(owner, "inport", comments.Inports, entityIO.In); err != nil {
		return err
	}
	return validatePortTags(owner, "outport", comments.Outports, entityIO.Out)
}

// validatePortTags checks the port tags of one side: each tag names a port of
// the entity, no port is documented twice, and every port is documented.
func validatePortTags(owner, portKind string, tags []src.PortTag, ports map[string]src.Port) *compiler.Error {
	documented := make(map[string]*src.PortTag, len(tags))
	for i := range tags {
		tag := &tags[i]
		portName, err := resolvePortTag(owner, portKind, tag, ports)
		if err != nil {
			return err
		}
		if first, ok := documented[portName]; ok {
			return &compiler.Error{
				Message: describeTaggedPort(portKind, portName) + " is documented twice",
				Note: fmt.Sprintf(
					"Each %s has one `@%s` tag; the first one is on line %d.",
					portKind, portKind, first.Meta.Start.Line,
				),
				Help: []string{"remove this tag, or merge its description into the first one"},
				Meta: &tag.Meta,
			}
		}
		documented[portName] = tag
	}

	for _, portName := range slices.Sorted(maps.Keys(ports)) {
		if _, ok := documented[portName]; !ok {
			return undocumentedPortError(owner, portKind, portName, new(ports[portName]))
		}
	}

	return nil
}

// resolvePortTag returns the name of the port that the tag documents.
func resolvePortTag(owner, portKind string, tag *src.PortTag, ports map[string]src.Port) (string, *compiler.Error) {
	if tag.Port == unnamedPortTag {
		if _, ok := ports[""]; ok && len(ports) == 1 {
			return "", nil
		}
		return "", &compiler.Error{
			Message: fmt.Sprintf("`@%s _` has no unnamed %s to refer to", portKind, portKind),
			Note: fmt.Sprintf(
				"`_` stands for the single unnamed %s; named %ss are documented by their names.",
				portKind, portKind,
			),
			Help: existingPortTagsHelp(portKind, ports),
			Meta: &tag.Meta,
		}
	}

	if _, ok := ports[tag.Port]; tag.Port != "" && ok {
		return tag.Port, nil
	}

	return "", &compiler.Error{
		Message: fmt.Sprintf("`@%s %s` documents an %s that %s doesn't have", portKind, tag.Port, portKind, owner),
		Note:    fmt.Sprintf("An `@%s` tag must name one of the %ss of the documented entity.", portKind, portKind),
		Help:    existingPortTagsHelp(portKind, ports),
		Meta:    &tag.Meta,
	}
}

// existingPortTagsHelp suggests a tag for each port of the side.
func existingPortTagsHelp(portKind string, ports map[string]src.Port) []string {
	help := make([]string, 0, len(ports))
	for _, name := range slices.Sorted(maps.Keys(ports)) {
		help = append(help, fmt.Sprintf("document the existing %s: `@%s %s`", portKind, portKind, portTagName(name)))
	}
	return help
}

// missingTagHelp suggests one tag line per undocumented port.
func missingTagHelp(portKind string, ports map[string]src.Port) []string {
	names := slices.Sorted(maps.Keys(ports))
	help := make([]string, 0, len(names))
	for _, name := range names {
		help = append(help, fmt.Sprintf("add `// @%s %s <description>` to the comment", portKind, portTagName(name)))
	}
	return help
}

func undocumentedPortError(owner, portKind, portName string, port *src.Port) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("%s of %s has no `@%s` tag", describeTaggedPort(portKind, portName), owner, portKind),
		Note:    commentTagsNote,
		Help:    []string{fmt.Sprintf("add `// @%s %s <description>` to the comment", portKind, portTagName(portName))},
		Meta:    &port.Meta,
	}
}

// portTagName is how a port tag names the port.
func portTagName(portName string) string {
	if portName == "" {
		return unnamedPortTag
	}
	return portName
}

func describeTaggedPort(portKind, portName string) string {
	if portName == "" {
		return "the unnamed " + portKind
	}
	return fmt.Sprintf("%s %#q", portKind, portName)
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
