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
		Inports: map[string]string{
			"start": "trigger",
			"data":  "payload",
		},
		Outports: map[string]string{
			"res": "result",
			"err": "error",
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
					Inports: map[string]string{
						"data": "payload",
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
					Inports: map[string]string{
						"start": "trigger",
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
					Inports: map[string]string{
						"unknown": "x",
						"data":    "ok",
					},
					Outports: map[string]string{
						"res": "ok",
						"err": "ok",
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "`@inport unknown` documents an inport that interface `Worker` doesn't have",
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
					Inports: map[string]string{
						"start": "trigger",
					},
					Outports: map[string]string{
						"res": "ok",
						"err": "ok",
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
					Inports: map[string]string{
						"start": "trigger",
						"data":  "payload",
					},
					Outports: map[string]string{
						"res": "ok",
					},
					Meta: core.Meta{},
				},
			},
			wantMessage: "outport `err` of interface `Worker` has no `@outport` tag",
			wantHelp:    []string{"add `// @outport err <description>` to the comment"},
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
		})
	}
}
