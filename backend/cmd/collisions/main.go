// Command collisions downloads Hamilton's open collision data and profiles it.
//
// This exists because the collision_hotspots table is still seeded with
// invented placeholder figures, and replacing them means first knowing what
// the real data actually contains. The City of Hamilton publishes two
// ArcGIS feature layers, and they disagree with each other in almost every
// interesting way — different row counts, different coverage, different
// coded vocabularies for the same concept, and only one of them has a
// position on the map. Guessing at a schema from the field names alone
// would produce a table that the first import fails against.
//
// Two subcommands, deliberately separate:
//
//   - fetch   pulls both layers to downloads/ as newline-delimited JSON.
//     Network-bound, slow, and polite about it. Idempotent, so running it
//     twice costs nothing and an interrupted run resumes.
//   - profile reads what fetch wrote and produces docs/COLLISION_DATA.md.
//     Pure local computation, so it can be re-run freely while the
//     questions being asked of the data change.
//
// Splitting them that way keeps the expensive half out of the loop: the
// profile gets rewritten a dozen times, the download happens once.
//
// Standard library only. This is a one-off analysis tool and it has no
// business adding a dependency to the service's go.mod to get one.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	// Paths default to the repository layout rather than the working
	// directory, so the tool behaves the same whether it is run from
	// backend/ or from the repository root.
	root := repoRoot()

	switch os.Args[1] {
	case "fetch":
		flags := flag.NewFlagSet("fetch", flag.ExitOnError)
		dir := flags.String("out", filepath.Join(root, "downloads"),
			"directory to write newline-delimited JSON and manifests into")
		force := flags.Bool("force", false,
			"re-download even if a complete local copy already exists")
		if err := flags.Parse(os.Args[2:]); err != nil {
			os.Exit(2)
		}
		if err := runFetch(*dir, *force); err != nil {
			fmt.Fprintln(os.Stderr, "fetch:", err)
			os.Exit(1)
		}

	case "profile":
		flags := flag.NewFlagSet("profile", flag.ExitOnError)
		dir := flags.String("in", filepath.Join(root, "downloads"),
			"directory holding the files written by fetch")
		out := flags.String("out", filepath.Join(root, "backend", "docs", "COLLISION_DATA.md"),
			"markdown file to write")
		if err := flags.Parse(os.Args[2:]); err != nil {
			os.Exit(2)
		}
		if err := runProfile(*dir, *out); err != nil {
			fmt.Fprintln(os.Stderr, "profile:", err)
			os.Exit(1)
		}

	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `collisions — download and profile Hamilton's open collision data

  collisions fetch   [-out downloads] [-force]
  collisions profile [-in downloads] [-out backend/docs/COLLISION_DATA.md]
`)
}

// repoRoot locates the repository from this source file's own path.
//
// runtime.Caller gives the absolute path of this file as it was at compile
// time, which for a tool that is always `go run` or `go build` from inside
// the tree is reliable and saves threading a flag through everything. If it
// ever fails — a stripped binary moved elsewhere — the caller falls back to
// relative paths, which is what -out and -in are for.
func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	// .../backend/cmd/collisions/main.go -> three directories up.
	return filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
}
