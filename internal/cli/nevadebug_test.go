// File nevadebug_test.go tests parsing of the NEVADEBUG environment variable
// into golang.NevaDebug settings.

package cli

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler/backend/golang"
	"github.com/stretchr/testify/require"
)

// TestParseNevaDebug covers the GODEBUG-like syntax of NEVADEBUG: known keys
// with 0 or 1, empty entries, overrides, and rejection of anything else.
func TestParseNevaDebug(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		wantErr string
		want    golang.NevaDebug
	}{
		{name: "unset", value: "", want: golang.NevaDebug{}},
		{name: "graph_wiring", value: "graph_wiring=1", want: golang.NevaDebug{GraphWiring: true}},
		{name: "msg_immutability", value: "msg_immutability=1", want: golang.NevaDebug{MsgImmutability: true}},
		{name: "goroutine_leaks", value: "goroutine_leaks=1", want: golang.NevaDebug{GoroutineLeaks: true}},
		{name: "port_types", value: "port_types=1", want: golang.NevaDebug{PortTypes: true}},
		{
			name:  "multiple enabled",
			value: "graph_wiring=1,msg_immutability=1,goroutine_leaks=1,port_types=1",
			want: golang.NevaDebug{
				GraphWiring:     true,
				MsgImmutability: true,
				GoroutineLeaks:  true,
				PortTypes:       true,
			},
		},
		{name: "disabled", value: "graph_wiring=0,port_types=0", want: golang.NevaDebug{}},
		{
			name:  "later setting wins",
			value: "graph_wiring=1,graph_wiring=0,goroutine_leaks=1,goroutine_leaks=0,port_types=1,port_types=0",
			want:  golang.NevaDebug{},
		},
		{
			name:  "empty entries and spaces",
			value: " , graph_wiring=1 , port_types=1 ,",
			want:  golang.NevaDebug{GraphWiring: true, PortTypes: true},
		},
		{
			name:    "unknown key",
			value:   "unknown=1",
			wantErr: `NEVADEBUG: unknown setting "unknown" (known settings: graph_wiring, msg_immutability, goroutine_leaks, port_types)`,
		},
		{
			name:    "legacy validation key rejected",
			value:   "validation=1",
			wantErr: `NEVADEBUG: unknown setting "validation" (known settings: graph_wiring, msg_immutability, goroutine_leaks, port_types)`,
		},
		{
			name:    "legacy types key rejected",
			value:   "types=1",
			wantErr: `NEVADEBUG: unknown setting "types" (known settings: graph_wiring, msg_immutability, goroutine_leaks, port_types)`,
		},
		{
			name:    "no all shortcut",
			value:   "all=1",
			wantErr: `NEVADEBUG: unknown setting "all" (known settings: graph_wiring, msg_immutability, goroutine_leaks, port_types)`,
		},
		{name: "missing value", value: "graph_wiring", wantErr: `NEVADEBUG: setting "graph_wiring" must have the form key=value`},
		{name: "non-binary value", value: "graph_wiring=true", wantErr: `NEVADEBUG: setting "graph_wiring" must be 0 or 1, got "true"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseNevaDebug(test.value)
			if test.wantErr != "" {
				require.EqualError(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}
