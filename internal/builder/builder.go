// Package builder runs the site's build: jobs in a pool, in phases, with
// change detection, and for `sorg loop`, a file watcher, a development server,
// and live reloading of pages after a rebuild.
package builder

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Public
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Config contains configuration.
type Config struct {
	// Concurrency is the number of concurrent workers to run during the build
	// step.
	//
	// Defaults to 10.
	Concurrency int

	// Log specifies a logger to use.
	//
	// Defaults to an instance of Logger running at informational level.
	Log LoggerInterface

	// LogColor specifies whether messages sent to Log should be color. You may
	// want to set to true if you know output is going to a terminal.
	//
	// Defaults to false.
	LogColor bool

	// Port specifies the port on which to serve content from TargetDir over
	// HTTP.
	//
	// Defaults to not running if left unset.
	Port int

	// SourceDir is the directory containing source files.
	//
	// Defaults to ".".
	SourceDir string

	// TargetDir is the directory where the site will be built to.
	//
	// Defaults to "./public".
	TargetDir string

	// LiveReload indicates that the development server should reload pages
	// after a rebuild.
	//
	// Defaults to false.
	LiveReload bool
}

// Build is one of the main entry points to the program. Call this to build
// only one time.
func Build(config *Config, f func(*Context) []error) {
	buildComplete := newBuildNotifier()
	finish := make(chan struct{}, 1)

	// Signal the build loop to finish immediately
	finish <- struct{}{}

	c := initContext(config, nil)
	ensureTargetDir(c)

	success := build(c, f, finish, buildComplete)
	if !success {
		os.Exit(1)
	}
}

// BuildLoop is one of the main entry points to the program. Call this to build
// in a perpetual loop.
func BuildLoop(config *Config, f func(*Context) []error) {
	buildComplete := newBuildNotifier()
	finish := make(chan struct{}, 1)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		exitWithError(fmt.Errorf("error starting watcher: %w", err))
	}
	defer watcher.Close()

	c := initContext(config, watcher)
	ensureTargetDir(c)

	// Serve HTTP
	var server *http.Server
	go func() {
		server = startServingTargetDirHTTP(c, buildComplete)
	}()

	// Run the build loop. Loops forever until receiving on finish.
	go build(c, f, finish, buildComplete)

	// Listen for signals. The build loop will gracefully exit and re-exec itself upon
	// receipt of USR2.
	signals := make(chan os.Signal, 1024)
	signal.Notify(signals, syscall.SIGUSR2)
	for {
		s := <-signals
		if s == syscall.SIGUSR2 {
			shutdownAndExec(c, finish, watcher, server)
		}
	}
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Runs an infinite built loop until a signal is received over the `finish`
// channel.
//
// Returns true of the last build was successful and false otherwise.
func build(c *Context, f func(*Context) []error,
	finish chan struct{}, buildComplete *buildNotifier,
) bool {
	rebuild := make(chan map[string]struct{})
	rebuildDone := make(chan struct{})

	if c.Watcher != nil {
		go watchChanges(c, c.Watcher.Events, c.Watcher.Errors,
			rebuild, rebuildDone)
	}

	// Paths that changed on the last loop (as discovered via fsnotify). If
	// set, we go into quick build mode with only these paths activated, and
	// unset them afterwards. This saves us doing lots of checks on the
	// filesystem and makes jobs much faster to run.
	var lastChangedSources map[string]struct{}

	for {
		c.Log.Debugf("Start loop")
		c.ResetBuild()
		c.StartRound()

		if lastChangedSources != nil {
			c.QuickPaths = lastChangedSources
		}

		errors := f(c)

		// Always wait on the last round, since the build function might not
		// have. Whether its jobs are still queued says nothing about whether
		// there were any, because workers may have picked them all up already.
		//
		// Wait returns errors from every round, so leave out any that the
		// build function already returned.
		for _, err := range c.Wait() {
			if !slices.Contains(errors, err) {
				errors = append(errors, err)
			}
		}

		// Context's Wait restarts the pool, so wait on that one more time to
		// shut it back down.
		c.Pool.Wait()

		buildDuration := time.Since(c.Stats.Start)

		c.Pool.logErrors(errors)
		c.Pool.logSlowest(c.Stats.JobsExecuted)

		success := len(c.Stats.JobsErrored) == 0

		c.Log.Infof(
			c.colorizer.Bold(colorByStatus(c, "Built site in %s", success))+
				" (loop took %v; total non-parallel time %v)",
			buildDuration.Truncate(100*time.Microsecond),
			c.Stats.LoopDuration.Truncate(100*time.Microsecond),
			calculateTotalDuration(c.Stats.JobsExecuted).Truncate(100*time.Microsecond),
		)
		c.Log.Infof(
			"%v of %v job(s) did work in %v round(s); "+
				c.colorizer.Bold(colorByStatus(c, "%v errored", success)),
			len(c.Stats.JobsExecuted), c.Stats.NumJobs, c.Stats.NumRounds, len(c.Stats.JobsErrored),
		)

		c.QuickPaths = nil

		buildComplete.Broadcast()

		if c.FirstRun {
			c.FirstRun = false
		} else {
			rebuildDone <- struct{}{}
		}

		select {
		case <-finish:
			c.Log.Infof("Build loop detected finish signal; stopping")
			return len(errors) < 1

		case lastChangedSources = <-rebuild:
			c.Log.Infof("Build loop detected change on %v; rebuilding",
				mapKeys(lastChangedSources))
		}
	}
}

func colorByStatus(c *Context, s string, success bool) string {
	if success {
		return c.colorizer.Green(s)
	}

	return c.colorizer.Red(s)
}

// Calculates the total duration given a set of jobs.
func calculateTotalDuration(jobs []*Job) time.Duration {
	var totalTime time.Duration
	for _, job := range jobs {
		totalTime += job.Duration
	}
	return totalTime
}

// Ensures that the configured TargetDir exists. We want to do this early (i.e.
// before the build loop) so that we can start the HTTP server right away
// instead of waiting for a build.
func ensureTargetDir(c *Context) {
	if err := os.MkdirAll(c.TargetDir, 0o755); err != nil {
		exitWithError(fmt.Errorf("error creating target directory: %w", err))
	}
}

// Exits with status 1 after printing the given error to stderr.
func exitWithError(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

// Takes a configuration and initializes it with defaults for any
// properties that weren't expressly filled in.
func initConfigDefaults(config *Config) *Config {
	if config == nil {
		config = &Config{}
	}

	if config.Concurrency <= 0 {
		config.Concurrency = 50
	}

	if config.Log == nil {
		config.Log = &Logger{Level: LevelInfo}
	}

	if config.SourceDir == "" {
		config.SourceDir = "."
	}

	if config.TargetDir == "" {
		config.TargetDir = "./public"
	}

	return config
}

// Initializes a new context from the given configuration.
func initContext(config *Config, watcher *fsnotify.Watcher) *Context {
	config = initConfigDefaults(config)

	return NewContext(&Args{
		Log:        config.Log,
		LogColor:   config.LogColor,
		Port:       config.Port,
		Pool:       NewPool(config.Log, config.Concurrency),
		SourceDir:  config.SourceDir,
		TargetDir:  config.TargetDir,
		Watcher:    watcher,
		LiveReload: config.LiveReload,
	})
}

// Extract the names of keys out of a map and return them as a slice.
func mapKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

// Replaces the current process with a fresh one by invoking the same
// executable with the operating system's exec syscall. This is prompted by the
// USR2 signal and is intended to allow the process to refresh itself in the
// case where it's source files changed and it was recompiled.
//
// The fsnotify watcher and HTTP server are shut down as gracefully as possible
// before the replacement occurs.
func shutdownAndExec(c *Context, finish chan struct{},
	watcher *fsnotify.Watcher, server *http.Server,
) {
	// Tell the build loop to finish up
	finish <- struct{}{}

	// DANGER: Defers don't seem to get called on the re-exec, so even though
	// we have a defer which closes our watcher, it won't close, leading to
	// file descriptor leaking. Close it manually here instead.
	watcher.Close()

	// A context that will act as a timeout for connections
	// that are still running as we try and shut down the HTTP
	// server.
	timeoutCtx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	c.Log.Infof("Shutting down HTTP server")
	if err := server.Shutdown(timeoutCtx); err != nil {
		exitWithError(err)
	}

	cancel()

	// Returns an absolute path.
	execPath, err := os.Executable()
	if err != nil {
		exitWithError(err)
	}

	c.Log.Infof("Execing process '%s' with args %+v\n", execPath, os.Args)
	if err := syscall.Exec(execPath, os.Args, os.Environ()); err != nil { //nolint:gosec // re-execs this same binary with its own arguments
		exitWithError(err)
	}
}
