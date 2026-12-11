package seedcatalog

import (
	"os"
	"path/filepath"
	"strings"
)

// FindCatalogFile locates a catalog file. An explicit directory wins.
// Otherwise the search walks from the working directory up to the filesystem
// root, then from the binary's directory, and returns the first
// catalog/<name> that exists.
func FindCatalogFile(name, catalogDir string) string {
	if dir := strings.TrimSpace(catalogDir); dir != "" {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
		return ""
	}
	return FindCatalogIn(catalogSearchRoots(), name)
}

// FindCatalogIn returns the first catalog/<name> under roots.
func FindCatalogIn(roots []string, name string) string {
	seen := map[string]struct{}{}
	for _, dir := range roots {
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		path := filepath.Join(dir, "catalog", name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// ParentDirs is start and each parent up to the filesystem root.
func ParentDirs(start string) []string {
	var out []string
	dir := filepath.Clean(start)
	for {
		out = append(out, dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return out
		}
		dir = parent
	}
}

func catalogSearchRoots() []string {
	var roots []string
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, ParentDirs(wd)...)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, ParentDirs(filepath.Dir(exe))...)
	}
	return roots
}
