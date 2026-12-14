package parser

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

//nolint:gocyclo,cyclop // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s *treeShapeListener) parseLeadingComments(
	entityLine int,
	ports *src.IO,
) (*src.Comments, *compiler.Error) {
	lines, startLine, stopLine := s.leadingCommentLines(entityLine)
	if len(lines) == 0 {
		return nil, nil
	}

	comments := &src.Comments{
		Inports:  map[string]string{},
		Outports: map[string]string{},
		Meta: core.Meta{
			Start: core.Position{Line: startLine, Column: 0},
			Stop:  core.Position{Line: stopLine, Column: 0},
			Location: core.Location{
				ModRef:   s.loc.ModRef,
				Package:  s.loc.Package,
				Filename: s.loc.Filename,
			},
		},
	}

	textBuf := make([]string, 0, len(lines))
	for idx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			s.flushTextBlock(comments, textBuf)
			textBuf = textBuf[:0]
			continue
		}

		if !strings.HasPrefix(trimmed, "@") {
			textBuf = append(textBuf, line)
			continue
		}

		s.flushTextBlock(comments, textBuf)
		textBuf = textBuf[:0]

		tagName, tagValue := splitTag(trimmed[1:])
		if err := s.consumeTag(comments, ports, startLine+idx, tagName, tagValue); err != nil {
			return nil, err
		}
	}
	s.flushTextBlock(comments, textBuf)

	if len(comments.Inports) == 0 {
		comments.Inports = nil
	}
	if len(comments.Outports) == 0 {
		comments.Outports = nil
	}
	if len(comments.TextBlocks) == 0 && len(comments.Inports) == 0 &&
		len(comments.Outports) == 0 && len(comments.Examples) == 0 && len(comments.Tags) == 0 {
		return nil, nil
	}

	return comments, nil
}

//nolint:gocognit,cyclop // TODO(strict-lint phase 1): split port-tag handling from generic tags.
func (s *treeShapeListener) consumeTag(
	comments *src.Comments,
	ports *src.IO,
	tagLine int,
	tagName string,
	tagValue string,
) *compiler.Error {
	switch tagName {
	case "inport":
		portName, desc := splitFirstWord(tagValue)
		if portName == "" {
			return s.commentParseError(
				"`@inport` tag has no port name",
				"A port tag is written `@inport name description`.",
				[]string{"write the port name after the tag: `@inport name description`"},
				tagLine,
			)
		}
		if ports != nil {
			var err *compiler.Error
			portName, err = s.resolveCommentPortReference(ports.In, portName, "inport", tagLine)
			if err != nil {
				return err
			}
			if _, ok := ports.In[portName]; !ok {
				return s.commentParseError(
					fmt.Sprintf("`@inport` refers to inport %#q, which is not declared", portName),
					"A port tag must name a port of the declaration right below the comment.",
					declaredPortsHelp(ports.In, "inport"),
					tagLine,
				)
			}
		}
		comments.Inports[portName] = desc
	case "outport":
		portName, desc := splitFirstWord(tagValue)
		if portName == "" {
			return s.commentParseError(
				"`@outport` tag has no port name",
				"A port tag is written `@outport name description`.",
				[]string{"write the port name after the tag: `@outport name description`"},
				tagLine,
			)
		}
		if ports != nil {
			var err *compiler.Error
			portName, err = s.resolveCommentPortReference(ports.Out, portName, "outport", tagLine)
			if err != nil {
				return err
			}
			if _, ok := ports.Out[portName]; !ok {
				return s.commentParseError(
					fmt.Sprintf("`@outport` refers to outport %#q, which is not declared", portName),
					"A port tag must name a port of the declaration right below the comment.",
					declaredPortsHelp(ports.Out, "outport"),
					tagLine,
				)
			}
		}
		comments.Outports[portName] = desc
	case "example":
		comments.Examples = append(comments.Examples, tagValue)
	default:
		// Parser intentionally keeps unknown tags for CLI/AI and third-party tooling.
		comments.Tags = append(comments.Tags, src.CommentTag{
			Name:  tagName,
			Value: tagValue,
		})
	}

	return nil
}

// resolveCommentPortReference maps '_' in a port tag to the single anonymous
// port. Anonymous ports are only valid when they are the sole port on a side.
func (s *treeShapeListener) resolveCommentPortReference(
	ports map[string]src.Port,
	portName string,
	tagName string,
	tagLine int,
) (string, *compiler.Error) {
	if portName != "_" {
		return portName, nil
	}

	if len(ports) == 1 {
		if _, ok := ports[""]; ok {
			return "", nil
		}
	}

	return "", s.commentParseError(
		fmt.Sprintf("`@%s _` has no single unnamed port to refer to", tagName),
		"`_` stands for the single unnamed port of a side; every other port is documented by its name.",
		[]string{fmt.Sprintf("write the port name instead: `@%s name description`", tagName)},
		tagLine,
	)
}

func (s *treeShapeListener) flushTextBlock(comments *src.Comments, textLines []string) {
	if len(textLines) == 0 {
		return
	}
	comments.TextBlocks = append(comments.TextBlocks, strings.Join(textLines, "\n"))
}

func (s *treeShapeListener) leadingCommentLines(entityLine int) ([]string, int, int) {
	if entityLine <= 1 || entityLine-2 >= len(s.sourceLines) {
		return nil, 0, 0
	}

	lineIdx := entityLine - 2 // 0-based line before entity declaration.
	line := strings.TrimSpace(s.sourceLines[lineIdx])
	if !strings.HasPrefix(line, "//") {
		return nil, 0, 0
	}

	raw := make([]string, 0, 8)
	start := lineIdx + 1
	stop := lineIdx + 1
	for ; lineIdx >= 0; lineIdx-- {
		trimmed := strings.TrimSpace(s.sourceLines[lineIdx])
		if !strings.HasPrefix(trimmed, "//") {
			break
		}
		content := strings.TrimPrefix(trimmed, "//")
		content = strings.TrimPrefix(content, " ")
		raw = append(raw, content)
		start = lineIdx + 1
	}

	// reverse to keep source order.
	for left, right := 0, len(raw)-1; left < right; left, right = left+1, right-1 {
		raw[left], raw[right] = raw[right], raw[left]
	}

	return raw, start, stop
}

func splitTag(s string) (string, string) {
	name, value := splitFirstWord(s)
	return strings.ToLower(name), value
}

func splitFirstWord(text string) (string, string) {
	parts := strings.Fields(text)
	if len(parts) == 0 {
		return "", ""
	}
	name := parts[0]
	idx := strings.Index(text, name)
	rest := strings.TrimSpace(text[idx+len(name):])
	return name, rest
}

// declaredPortsHelp suggests the ports a tag can refer to.
func declaredPortsHelp(ports map[string]src.Port, tagName string) []string {
	names := make([]string, 0, len(ports))
	for name := range ports {
		if name != "" {
			names = append(names, fmt.Sprintf("`@%s %s`", tagName, name))
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return []string{"use a declared port: " + strings.Join(names, ", ")}
}

// commentParseError reports a problem in the tag on the given line. It points
// at the `@` of the tag.
func (s *treeShapeListener) commentParseError(message, note string, help []string, line int) *compiler.Error {
	column := 0
	if line >= 1 && line <= len(s.sourceLines) {
		column = max(strings.Index(s.sourceLines[line-1], "@"), 0)
	}
	return &compiler.Error{
		Message: message,
		Note:    note,
		Help:    help,
		Meta: &core.Meta{
			Start: core.Position{
				Line:   line,
				Column: column,
			},
			Location: core.Location{
				ModRef:   s.loc.ModRef,
				Package:  s.loc.Package,
				Filename: s.loc.Filename,
			},
		},
	}
}
