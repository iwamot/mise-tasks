// Command tables checks how the pure functions, those in *_logic.go, are
// written and tested: each by tables of inputs and expected results. It looks
// below the current directory.
package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

func main() {
	dirs, err := read(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "tables:", err)
		os.Exit(2)
	}
	if len(dirs) == 0 {
		fmt.Fprintln(os.Stderr, "tables: found no *_logic.go")
		os.Exit(2)
	}
	status := 0
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		for _, found := range findings(dirs[dir]) {
			fmt.Fprintln(os.Stderr, found)
			status = 1
		}
	}
	os.Exit(status)
}

// read gives the text of the *_logic.go and *_logic_test.go files below root,
// by directory and then by path.
func read(root string) (map[string]map[string]string, error) {
	dirs := map[string]map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isLogic(path) {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		if dirs[dir] == nil {
			dirs[dir] = map[string]string{}
		}
		dirs[dir][path] = string(text)
		return nil
	})
	return dirs, err
}
