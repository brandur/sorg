package builder

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuild(t *testing.T) {
	t.Parallel()

	// Runs a single build, and returns its context, what it logged as errors,
	// and whether it succeeded.
	runBuild := func(t *testing.T, f func(*Context) []error) (*Context, string, bool) {
		t.Helper()

		var stderr bytes.Buffer
		c := initContext(&Config{
			Concurrency: 5,
			Log:         &Logger{Level: LevelError, stderrOverride: &stderr},
			TargetDir:   t.TempDir(),
		}, nil)

		finish := make(chan struct{}, 1)
		finish <- struct{}{}

		success := build(c, f, finish, newBuildNotifier())
		return c, stderr.String(), success
	}

	// Waits for the pool to have picked up every job, so that none are left in
	// the channel when the build function returns.
	waitForJobsPickedUp := func(t *testing.T, c *Context) {
		t.Helper()
		require.Eventually(t, func() bool { return len(c.Jobs) == 0 },
			5*time.Second, time.Millisecond)
	}

	t.Run("Success", func(t *testing.T) {
		t.Parallel()

		c, _, success := runBuild(t, func(c *Context) []error {
			c.AddJob("job", func() (bool, error) { return true, nil })
			waitForJobsPickedUp(t, c)
			return nil
		})
		require.True(t, success)
		require.Equal(t, 1, c.Stats.NumJobs)
		require.Len(t, c.Stats.JobsExecuted, 1)
	})

	t.Run("LastRoundErrorAfterJobsPickedUp", func(t *testing.T) {
		t.Parallel()

		c, stderr, success := runBuild(t, func(c *Context) []error {
			c.AddJob("job", func() (bool, error) { return true, errors.New("job error") })
			waitForJobsPickedUp(t, c)
			return nil
		})
		require.False(t, success)
		require.Len(t, c.Stats.JobsErrored, 1)
		require.Equal(t, 1, strings.Count(stderr, "job error"))
	})

	t.Run("EarlierRoundError", func(t *testing.T) {
		t.Parallel()

		c, stderr, success := runBuild(t, func(c *Context) []error {
			c.AddJob("job", func() (bool, error) { return true, errors.New("job error") })
			return c.Wait()
		})
		require.False(t, success)
		require.Len(t, c.Stats.JobsErrored, 1)
		require.Equal(t, 1, strings.Count(stderr, "job error"))
	})
}
