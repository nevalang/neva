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
		{name: "enabled", value: "validation=1", want: nevaDebug{validation: true}},
		{name: "immutability", value: "immutability=1", want: nevaDebug{immutability: true}},
		{name: "protocol", value: "protocol=1", want: nevaDebug{protocol: true}},
		{name: "leaks", value: "leaks=1", want: nevaDebug{leaks: true}},
		{name: "deadlock", value: "deadlock=1", want: nevaDebug{deadlock: true}},
		{
			name:  "all enabled",
			value: "validation=1,immutability=1,protocol=1,leaks=1,deadlock=1",
			want: nevaDebug{
				validation:   true,
				immutability: true,
				protocol:     true,
				leaks:        true,
				deadlock:     true,
			},
		},
		{name: "disabled", value: "validation=0", want: nevaDebug{}},
		{name: "later setting wins", value: "validation=1,validation=0,deadlock=1,deadlock=0", want: nevaDebug{}},
		{name: "empty entries and spaces", value: " , validation=1 ,", want: nevaDebug{validation: true}},
		{
			name:    "unknown key",
			value:   "unknown=1",
			wantErr: `NEVADEBUG: unknown setting "unknown" (known settings: validation, immutability, protocol, leaks, deadlock)`,
		},
		{name: "missing value", value: "validation", wantErr: `NEVADEBUG: setting "validation" must have the form key=value`},
		{name: "non-binary value", value: "validation=true", wantErr: `NEVADEBUG: setting "validation" must be 0 or 1, got "true"`},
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
