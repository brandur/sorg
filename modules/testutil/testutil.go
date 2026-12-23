// Package testutil provides helpers for tests.
//
// Importing it changes the working directory to the project's root, so that
// tests in any package can use paths relative to it, like `views/`.
package testutil

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/brandur/sorg/modules/builder"
)

func init() {
	// This file is `modules/testutil/testutil.go`, so the root is two
	// directories up from it.
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		panic("testutil: couldn't find the project's root")
	}
	if err := os.Chdir(filepath.Join(filepath.Dir(filename), "..", "..")); err != nil {
		panic(err)
	}
}

// NewContext returns a builder.Context suitable for tests.
func NewContext() *builder.Context {
	return builder.NewContext(&builder.Args{Log: &builder.Logger{Level: builder.LevelInfo}})
}
