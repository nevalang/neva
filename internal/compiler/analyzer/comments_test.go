package analyzer

import (
	"testing"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestValidateEntityComments(t *testing.T) {
	baseIO := src.IO{
		In: map[string]src.Port{
			"start": {},
			"data":  {},
		},
		Out: map[string]src.Port{
			"res": {},
			"err": {},
		},
	}

	baseComments := &src.Comments{
		Inports: []src.PortTag{
			{Port: "start", Description: "trigger"},
			{Port: "data", Description: "payload"},
		},
		Outports: []src.PortTag{
			{Port: "res", Description: "result"},
			{Port: "err", Description: "error"},
		},
		Meta: core.Meta{
			Location: core.Location{
				Filename: "main.neva",
			},
		},
	}

	tests := []struct {
		name        string
		wantMessage string
		wantHelp    []string
		entity      src.Entity
		wantLine    int // line of the error, when the test checks it
	}{
		{
			name: "valid complete comments for interface",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: baseComments,
			},
		},
		{
			name: "type entity with port tags is rejected before pair check",
			entity: src.Entity{
				Kind: src.TypeEntity,
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "data", Description: "payload"},
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "doc comment of type `Worker` has `@inport` or `@outport` tags",
			wantHelp:    []string{"remove the port tags from the comment"},
		},
		{
			name: "inports without outports are rejected",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "start", Description: "trigger"},
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "doc comment of interface `Worker` has `@inport` tags but no `@outport` tags",
			wantHelp: []string{
				"add `// @outport err <description>` to the comment",
				"add `// @outport res <description>` to the comment",
			},
		},
		{
			name: "unknown inport is rejected",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "unknown", Description: "x", Meta: tagAt(3)},
						{Port: "data", Description: "ok"},
					},
					Outports: []src.PortTag{
						{Port: "res", Description: "ok"},
						{Port: "err", Description: "ok"},
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "`@inport unknown` documents an inport that interface `Worker` doesn't have",
			wantLine:    3,
			wantHelp: []string{
				"document the existing inport: `@inport data`",
				"document the existing inport: `@inport start`",
			},
		},
		{
			name: "missing inport coverage is rejected",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "start", Description: "trigger"},
					},
					Outports: []src.PortTag{
						{Port: "res", Description: "ok"},
						{Port: "err", Description: "ok"},
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "inport `data` of interface `Worker` has no `@inport` tag",
			wantHelp:    []string{"add `// @inport data <description>` to the comment"},
		},
		{
			name: "missing outport coverage is rejected",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "start", Description: "trigger"},
						{Port: "data", Description: "payload"},
					},
					Outports: []src.PortTag{
						{Port: "res", Description: "ok"},
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "outport `err` of interface `Worker` has no `@outport` tag",
			wantHelp:    []string{"add `// @outport err <description>` to the comment"},
		},
		{
			name: "unnamed port tag documents the single unnamed port",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: src.IO{In: map[string]src.Port{"": {}}, Out: map[string]src.Port{"": {}}},
				},
				Comments: &src.Comments{
					Inports:  []src.PortTag{{Port: "_", Description: "message"}},
					Outports: []src.PortTag{{Port: "_", Description: "result"}},
				},
			},
		},
		{
			name: "unnamed port tag without an unnamed port is rejected",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "_", Description: "x", Meta: tagAt(2)},
					},
					Outports: []src.PortTag{
						{Port: "res", Description: "ok"},
						{Port: "err", Description: "ok"},
					},
				},
			},
			wantMessage: "`@inport _` has no unnamed inport to refer to",
			wantHelp: []string{
				"document the existing inport: `@inport data`",
				"document the existing inport: `@inport start`",
			},
			wantLine: 2,
		},
		{
			name: "port documented twice is rejected at the second tag",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: baseIO,
				},
				Comments: &src.Comments{
					Inports: []src.PortTag{
						{Port: "start", Description: "trigger", Meta: tagAt(2)},
						{Port: "data", Description: "payload", Meta: tagAt(3)},
						{Port: "start", Description: "again", Meta: tagAt(4)},
					},
					Outports: []src.PortTag{
						{Port: "res", Description: "ok"},
						{Port: "err", Description: "ok"},
					},
				},
			},
			wantMessage: "inport `start` is documented twice",
			wantHelp:    []string{"remove this tag, or merge its description into the first one"},
			wantLine:    4,
		},
		{
			name: "unnamed port without a tag is named with underscore",
			entity: src.Entity{
				Kind: src.InterfaceEntity,
				Interface: src.Interface{
					IO: src.IO{In: map[string]src.Port{"": {}}, Out: map[string]src.Port{"": {}, "err": {}}},
				},
				Comments: &src.Comments{
					Inports:  []src.PortTag{{Port: "_", Description: "message"}},
					Outports: []src.PortTag{{Port: "err", Description: "failure"}},
				},
			},
			wantMessage: "the unnamed outport of interface `Worker` has no `@outport` tag",
			wantHelp:    []string{"add `// @outport _ <description>` to the comment"},
		},
		{
			name: "port tags on a type point at the first tag",
			entity: src.Entity{
				Kind: src.TypeEntity,
				Comments: &src.Comments{
					Outports: []src.PortTag{{Port: "res", Description: "x", Meta: tagAt(5)}},
				},
			},
			wantMessage: "doc comment of type `Worker` has `@inport` or `@outport` tags",
			wantHelp:    []string{"remove the port tags from the comment"},
			wantLine:    5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateEntityComments("Worker", &tt.entity)
			if tt.wantMessage == "" {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			require.Equal(t, tt.wantMessage, err.Message)
			require.NotEmpty(t, err.Note)
			require.Equal(t, tt.wantHelp, err.Help)
			if tt.wantLine != 0 {
				require.Equal(t, tt.wantLine, err.Meta.Start.Line)
			}
		})
	}
}

func tagAt(line int) core.Meta {
	return core.Meta{Start: core.Position{Line: line}, Stop: core.Position{Line: line}}
}
