+++
hook = "Go 1.28 brings us custom lints baked into `go test` (experimental for now). No compiled lint binary required."
published_at = 2026-12-28T23:27:34-06:00
title = "Vetfiles: Custom lints in Go 1.28"
+++

I almost missed that the feature I've always wanted is coming in Go 1.28 under a `GOEXPERIMENT` flag. Vetfiles, AKA "workspace-defined vet checks", AKA custom lints.

`golangci-lint` supports arbitrary linters, but to use them you have to build your linters into a custom binary, distribute it to every developer, and keep it updated. Very difficult/inconvenient, especially for small teams without an elaborate development pipeline.

Go 1.28 is about to make that trivial.

In `go.vet` you'll reference a custom analyzer:

```
// Lint struct field order in every package of this module.
enable ./... github.com/brandur/vetfiles-test/fieldorder.Analyzer
```

That lives elsewhere in the same project:

``` go
// Package fieldorder defines an analyzer that checks that
// struct fields are in alphabetical order, with a field
// named "ID" hoisted to the top.
package fieldorder

import (
    "cmp"
    "go/analysis"
    "go/ast"
    "slices"
    "strings"
)

var Analyzer = &analysis.Analyzer{
    Name: "fieldorder",
    Doc: `check that struct fields are in alphabetical order,
with ID first

Names are compared case-insensitively, and an embedded
field is ordered by its type name. Blank (_) fields and
generated files are ignored. At most one problem is
reported per struct.`,
    Run: run,
}

func run(pass *analysis.Pass) (any, error) {
    ...
}
```

It drives me nuts when struct fields are ordered randomly (i.e. in whatever order they were added). It makes structs unnecessarily hard to read and look disorganized, and leads to more conflicts as multiple people add new fields at the bottom of a struct across branches.

Our custom linter is about to solve that. All struct properties must be ordered alphabetically, with the exception of `ID`, which should appear at the top.

Now, if we have some invalid code in the project:

``` go
// BadID is strictly alphabetical, but ID isn't at the top.
type BadID struct {
    CreatedAt string
    ID        int64
    Name      string
}

// BadOrder has ID at the top, but the rest is out of order.
type BadOrder struct {
    ID        int64
    Name      string
    CreatedAt string
}
```

`go test` reads the `go.vet` file and picks up the custom lint:

``` sh
$ GOEXPERIMENT=vetfiles go test ./...
example/example.go:15:2: struct field ID should come first
example/example.go:23:2: struct field CreatedAt should come before Name (fields must be alphabetical, with ID first)
go.vet:2:1:     from analyzer "fieldorder" (github.com/brandur/vetfiles-test/fieldorder.Analyzer), enabled here
FAIL    github.com/brandur/vetfiles-test/example [build failed]
ok      github.com/brandur/vetfiles-test/fieldorder    0.183s
```

It's PERFECT. I can't tell you how long I've wanted this exact feature. Not a feature like this one. This _exact_ feature. So many pedantic code reviews on my part would've become a simple "LGTM".

The only problem is it won't be ready until February ’27 (and in `GOEXPERIMENT` form), with a full release planned for Go 1.29. Even if it were to come out today, it's already on the eve of no one caring much about code style anymore. It's cheaper than an `AGENTS.md` rule and I'm immeasurably glad to have it, but it would've been lovely five years ago.

Another downside: automatic fixes for lints are [explicitly out of scope](https://github.com/golang/go/issues/82464#issuecomment-6457772283). Since LLMs will be doing ~all the fixing this isn't as much of a problem as it might've been, but it's always better to have the full end-to-end feature.
