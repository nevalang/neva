package cli

import (
	"testing"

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
		want    nevaDebug
	}{
		{name: "unset", value: "", want: nevaDebug{}},
		{name: "enabled", value: "graph_wiring=1", want: nevaDebug{graphWiring: true}},
		{name: "disabled", value: "graph_wiring=0", want: nevaDebug{}},
		{name: "later setting wins", value: "graph_wiring=1,graph_wiring=0", want: nevaDebug{}},
		{name: "empty entries and spaces", value: " , graph_wiring=1 ,", want: nevaDebug{graphWiring: true}},
		{name: "unknown key", value: "unknown=1", wantErr: `NEVADEBUG: unknown setting "unknown" (known settings: graph_wiring)`},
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
