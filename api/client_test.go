package api

import (
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

func TestParseResponseTimeout(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    time.Duration
		wantErr string
	}{
		{name: "unset uses the default", raw: "", want: 60 * time.Second},
		{name: "blank uses the default", raw: "  ", want: 60 * time.Second},
		{name: "duration string", raw: "2m", want: 2 * time.Minute},
		{name: "compound duration", raw: "1m30s", want: 90 * time.Second},
		{name: "seconds", raw: "90s", want: 90 * time.Second},
		{name: "bare integer is seconds", raw: "120", want: 120 * time.Second},
		{name: "surrounding whitespace is ignored", raw: " 30 ", want: 30 * time.Second},
		{name: "zero disables the timeout", raw: "0", want: 0},
		{name: "zero duration disables the timeout", raw: "0s", want: 0},
		{name: "negative duration", raw: "-5s", wantErr: `invalid timeout "-5s": must not be negative`},
		{name: "negative integer", raw: "-5", wantErr: `invalid timeout "-5": must not be negative`},
		{name: "not a duration", raw: "soon", wantErr: `invalid timeout "soon": use a duration like 90s or 2m, or a number of seconds`},
		{name: "fraction without unit", raw: "1.5", wantErr: `invalid timeout "1.5": use a duration like 90s or 2m, or a number of seconds`},
		{name: "integer too negative for a duration", raw: "-99999999999999999999", wantErr: `invalid timeout "-99999999999999999999": must not be negative`},
		{name: "integer too large for a duration", raw: "99999999999999", wantErr: `invalid timeout "99999999999999": too large`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseResponseTimeout(tt.raw)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfiguredResponseTimeout(t *testing.T) {
	setup := func(t *testing.T) {
		t.Helper()
		viper.Reset()
		t.Cleanup(viper.Reset)

		// Mirrors internal/cmd/root: the env var only reaches keys read through viper.Get*.
		viper.SetEnvPrefix("jira")
		viper.AutomaticEnv()
		viper.SetConfigType("yaml")
	}

	t.Run("default when nothing is set", func(t *testing.T) {
		setup(t)

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, 60*time.Second, got)
	})

	t.Run("duration string in the config file", func(t *testing.T) {
		setup(t)
		require.NoError(t, viper.ReadConfig(strings.NewReader("timeout: 2m\n")))

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, 2*time.Minute, got)
	})

	t.Run("unquoted integer in the config file is seconds", func(t *testing.T) {
		setup(t)
		require.NoError(t, viper.ReadConfig(strings.NewReader("timeout: 120\n")))

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, 120*time.Second, got)
	})

	t.Run("zero in the config file disables it", func(t *testing.T) {
		setup(t)
		require.NoError(t, viper.ReadConfig(strings.NewReader("timeout: 0\n")))

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, time.Duration(0), got)
	})

	t.Run("JIRA_TIMEOUT works without a config entry", func(t *testing.T) {
		setup(t)
		t.Setenv("JIRA_TIMEOUT", "90s")

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, 90*time.Second, got)
	})

	t.Run("JIRA_TIMEOUT overrides the config file", func(t *testing.T) {
		setup(t)
		require.NoError(t, viper.ReadConfig(strings.NewReader("timeout: 2m\n")))
		t.Setenv("JIRA_TIMEOUT", "0")

		got, err := configuredResponseTimeout()
		require.NoError(t, err)
		assert.Equal(t, time.Duration(0), got)
	})

	t.Run("an invalid value names the key", func(t *testing.T) {
		setup(t)
		t.Setenv("JIRA_TIMEOUT", "-1")

		_, err := configuredResponseTimeout()
		require.Error(t, err)
		assert.Contains(t, err.Error(), `invalid timeout "-1"`)
	})
}

func TestCheckNotificationsAvailable(t *testing.T) {
	cases := []struct {
		installation string
		available    bool
	}{
		{installation: jira.InstallationTypeCloud, available: true},
		{installation: "", available: true},
		{installation: jira.InstallationTypeLocal, available: false},
		{installation: " local ", available: false},
	}

	for _, tc := range cases {
		t.Run(tc.installation, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set("installation", tc.installation)

			err := CheckNotificationsAvailable()

			if tc.available {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, "notifications are available on Jira Cloud only")
		})
	}
}
