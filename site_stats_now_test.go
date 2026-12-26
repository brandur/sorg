package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStatsNowPeriods(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 26, 1, 10, 30, 0, time.UTC)

	periods, err := statsNowPeriods(now, 2)
	require.NoError(t, err)
	require.Equal(t, []statsPeriod{
		{"Now", time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC)},
		{"Yesterday", time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)},
		{"A week ago", time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)},
	}, periods)

	require.Equal(t,
		[]string{"2026-12-25-23", "2026-12-26-00", "2026-12-26-01", "2026-12-26-02"},
		statsPeriodLogHours(periods[:1]))

	for _, hours := range []int{0, 25} {
		_, err := statsNowPeriods(now, hours)
		require.ErrorContains(t, err, "hours must be from 1 to 24")
	}
}

func TestPrintStatsNow(t *testing.T) {
	t.Parallel()

	logsDir := t.TempDir()

	writeLog := func(name string, lines ...string) {
		t.Helper()
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		_, err := w.Write([]byte(strings.Join(lines, "")))
		require.NoError(t, err)
		require.NoError(t, w.Close())
		require.NoError(t, os.WriteFile(filepath.Join(logsDir, name), buf.Bytes(), 0o600))
	}

	line := func(dateTime, ip, reqPath, referrer string) string {
		return strings.Replace(dateTime, " ", "\t", 1) + "\tSEA\t100\t" + ip + "\tGET\tx\t" + reqPath +
			"\t200\t" + referrer + "\tMozilla/5.0%20(Macintosh)%20Chrome/150.0.0.0%20Safari/537.36\t-\t-\tHit\tid\tbrandur.org\thttps\t100\t0.001\t-\tTLSv1.3\tx\tHit\tHTTP/2.0\n"
	}

	periods, err := statsNowPeriods(time.Date(2026, 12, 26, 1, 10, 0, 0, time.UTC), 2)
	require.NoError(t, err)

	require.ErrorContains(t, printStatsNow(&bytes.Buffer{}, logsDir, periods, time.UTC), "no logs have arrived")

	writeLog("E2D97SPIHRBCUA.2026-12-25-23.abc.gz",
		line("2026-12-25 23:10:00", "192.0.2.1", "/", "https://news.ycombinator.com/"),
		line("2026-12-25 23:10:01", "192.0.2.1", "/assets/app.css", "-"),
		line("2026-12-25 23:20:00", "192.0.2.2", "/", "https://news.ycombinator.com/"),
		line("2026-12-25 23:20:01", "192.0.2.2", "/assets/app.css", "-"),
	)
	writeLog("E2D97SPIHRBCUA.2026-12-26-00.def.gz", line("2026-12-26 00:30:00", "192.0.2.1", "/now", "-"))
	writeLog("E2D97SPIHRBCUA.2026-12-25-00.ghi.gz",
		line("2026-12-25 00:30:00", "192.0.2.1", "/", "-"),
		line("2026-12-25 00:30:01", "192.0.2.1", "/assets/app.css", "-"),
	)

	var buf bytes.Buffer
	require.NoError(t, printStatsNow(&buf, logsDir, periods, time.UTC))
	require.Equal(t, `Fri Dec 25 23:00 to Sat Dec 26 01:00 UTC

              Humans   Views
Now                2       3
Yesterday          1       1
A week ago         -       -

Views in the hour from
23:00     2 `+strings.Repeat("█", 40)+`
00:00     1 `+strings.Repeat("█", 20)+`

Views  Top pages
    2  /
    1  /now

Humans  Top referrers
     2  Hacker News
`, buf.String())
}
