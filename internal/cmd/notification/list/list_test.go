package list

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rethab/jira-cli/pkg/jira"
)

// The command exits the process, so it runs in a copy of the test binary. The
// missing certificate would fail the creation of a client, which has to come
// after the check because it can already contact the server.
func TestListRefusesLocalBeforeCreatingClient(t *testing.T) {
	if caCert := os.Getenv("TEST_NOTIFICATION_CA_CERT"); caCert != "" {
		viper.Set("installation", jira.InstallationTypeLocal)
		viper.Set("auth_type", string(jira.AuthTypeMTLS))
		viper.Set("mtls.ca_cert", caCert)

		cmd := NewCmdNotificationList()
		cmd.SetArgs([]string{})
		_ = cmd.Execute()
		return
	}

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$") //nolint:gosec // Runs this test binary.
	cmd.Env = append(os.Environ(), "TEST_NOTIFICATION_CA_CERT="+filepath.Join(t.TempDir(), "missing.pem"))
	out, err := cmd.CombinedOutput()

	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, "Error: notifications are available on Jira Cloud only\n", string(out))
}

func TestSinceTime(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	original := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = original })

	// Still the 20th in UTC, so that the default has to go by the local day.
	now := time.Date(2026, 1, 20, 23, 30, 0, 0, time.UTC)

	t.Run("defaults to the start of the day 7 days ago", func(t *testing.T) {
		got, err := sinceTime("", now)

		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 1, 14, 0, 0, 0, 0, zone), got)
	})

	t.Run("a day starts at local midnight", func(t *testing.T) {
		got, err := sinceTime("2026-01-02", now)

		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 1, 2, 0, 0, 0, 0, zone), got)
	})

	t.Run("invalid value", func(t *testing.T) {
		for _, value := range []string{"yesterday", "2026-13-01", "2026-01-02 10:00:00"} {
			_, err := sinceTime(value, now)

			assert.Error(t, err, value)
		}
	})
}
