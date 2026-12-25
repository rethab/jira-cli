package init

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An unset flag has to stay distinguishable from --scoped-token=false, because only the former leads to a prompt.
func TestParseFlagsScopedToken(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want *bool
	}{
		{name: "unset"},
		{name: "set", args: []string{"--scoped-token"}, want: new(true)},
		{name: "disabled", args: []string{"--scoped-token=false"}, want: new(false)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewCmdInit()
			assert.NoError(t, cmd.ParseFlags(tc.args))
			assert.Equal(t, tc.want, parseFlags(cmd.Flags()).scopedToken)
		})
	}
}
