package pluginutil

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// CheckOutputCollisions rejects generated file names that would overwrite
// each other on a case-insensitive filesystem (macOS, Windows). It checks
// whole names as well as parent directories: Go and Java split packages
// into directories, so packages differing only by case land in one
// directory even when the file names inside that directory differ. A
// case-sensitive CI box would emit two `package` clauses into one folder,
// while a developer machine silently drops one package's files.
func CheckOutputCollisions(files map[string]string) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	seenNames := map[string]string{}
	seenDirs := map[string]string{}
	for _, name := range names {
		lower := strings.ToLower(name)
		if existing, ok := seenNames[lower]; ok {
			return fmt.Errorf("output files %q and %q collide on case-insensitive filesystems, rename one proto package or type", existing, name)
		}
		seenNames[lower] = name
		dir := path.Dir(name)
		if dir == "." || dir == "/" {
			continue
		}
		lowerDir := strings.ToLower(dir)
		if existing, ok := seenDirs[lowerDir]; ok && existing != dir {
			return fmt.Errorf("output directories %q and %q collide on case-insensitive filesystems, rename one proto package", existing, dir)
		}
		seenDirs[lowerDir] = dir
	}
	return nil
}
