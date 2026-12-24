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
		{name: "types enabled", value: "types=1", want: nevaDebug{types: true}},
		{name: "both enabled", value: "validation=1,types=1", want: nevaDebug{validation: true, types: true}},
		{name: "disabled", value: "validation=0,types=0", want: nevaDebug{}},
		{name: "later setting wins", value: "validation=1,validation=0,types=1,types=0", want: nevaDebug{}},
		{name: "empty entries and spaces", value: " , validation=1 , types=1 ,", want: nevaDebug{validation: true, types: true}},
		{name: "unknown key", value: "unknown=1", wantErr: `NEVADEBUG: unknown setting "unknown" (known settings: validation, types)`},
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
