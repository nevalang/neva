package parser

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func (s *treeShapeListener) parseLeadingComments(entityLine int) (*src.Comments, *compiler.Error) {
	lines, startLine, stopLine := s.leadingCommentLines(entityLine)
	if len(lines) == 0 {
		return nil, nil
	}

	comments := &src.Comments{
		Meta: core.Meta{
			Start:    core.Position{Line: startLine, Column: 0},
			Stop:     core.Position{Line: stopLine, Column: 0},
			Location: s.commentLocation(),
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

		if err := s.consumeTag(comments, trimmed[1:], startLine+idx); err != nil {
			return nil, err
		}
	}
	s.flushTextBlock(comments, textBuf)

	if len(comments.TextBlocks) == 0 && len(comments.Inports) == 0 &&
		len(comments.Outports) == 0 && len(comments.Examples) == 0 && len(comments.Tags) == 0 {
		return nil, nil
	}

	return comments, nil
}

// consumeTag adds the tag written on the given line to comments. It only
// fails when the tag can't be parsed: whether a port tag names a real port is
// checked by the analyzer.
func (s *treeShapeListener) consumeTag(comments *src.Comments, tag string, line int) *compiler.Error {
	tagName, tagValue := splitTag(tag)
	meta := s.tagMeta(line)

	switch tagName {
	case "inport", "outport":
		portName, desc := splitFirstWord(tagValue)
		if portName == "" {
			return &compiler.Error{
				Message: fmt.Sprintf("`@%s` tag has no port name", tagName),
				Note:    fmt.Sprintf("A port tag is written `@%s name description`.", tagName),
				Help:    []string{fmt.Sprintf("write the port name after the tag: `@%s name description`", tagName)},
				Meta:    &meta,
			}
		}
		portTag := src.PortTag{Port: portName, Description: desc, Meta: meta}
		if tagName == "inport" {
			comments.Inports = append(comments.Inports, portTag)
		} else {
			comments.Outports = append(comments.Outports, portTag)
		}
	case "example":
		comments.Examples = append(comments.Examples, tagValue)
	default:
		// Parser intentionally keeps unknown tags for CLI/AI and third-party tooling.
		comments.Tags = append(comments.Tags, src.CommentTag{
			Name:  tagName,
			Value: tagValue,
			Meta:  meta,
		})
	}

	return nil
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

// tagMeta spans the tag on the given line, from its `@` to the end of the line.
func (s *treeShapeListener) tagMeta(line int) core.Meta {
	meta := core.Meta{
		Start:    core.Position{Line: line},
		Stop:     core.Position{Line: line},
		Location: s.commentLocation(),
	}
	if line < 1 || line > len(s.sourceLines) {
		return meta
	}
	source := strings.TrimRight(s.sourceLines[line-1], " \t\r")
	start := max(strings.Index(source, "@"), 0)
	meta.Text = source[start:]
	meta.Start.Column = start
	meta.Stop.Column = len(source)
	return meta
}

func (s *treeShapeListener) commentLocation() core.Location {
	return core.Location{
		ModRef:   s.loc.ModRef,
		Package:  s.loc.Package,
		Filename: s.loc.Filename,
	}
}
