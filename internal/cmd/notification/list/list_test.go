package list

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

			assert.EqualError(t, err, `Invalid --since "`+value+`": expected format YYYY-MM-DD`)
		}
	})
}
