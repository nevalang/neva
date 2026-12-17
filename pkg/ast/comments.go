package ast

import "github.com/nevalang/neva/pkg/core"

// Comments is a parsed comment payload attached to an entity.
type Comments struct {
	TextBlocks []string     `json:"textBlocks,omitempty"`
	Inports    []PortTag    `json:"inports,omitempty"`
	Outports   []PortTag    `json:"outports,omitempty"`
	Examples   []string     `json:"examples,omitempty"`
	Tags       []CommentTag `json:"tags,omitempty"`
	Meta       core.Meta    `json:"meta"`
}

// PortTag is an `@inport` or `@outport` tag, in source order. The parser
// keeps the port name as written and doesn't check it against the entity:
// `_` stands for the single unnamed port of a side.
type PortTag struct {
	Port        string    `json:"port"`
	Description string    `json:"description,omitempty"`
	Meta        core.Meta `json:"meta"`
}

// CommentTag is a tag that the compiler doesn't interpret.
type CommentTag struct {
	Name  string    `json:"name,omitempty"`
	Value string    `json:"value,omitempty"`
	Meta  core.Meta `json:"meta"`
}
