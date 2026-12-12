package skills

import (
	"fmt"
	"path/filepath"
	"strings"
)

func readAliasFile(root, rel string) ([]byte, error) {
	if !safeLibraryRel(rel) {
		return nil, fmt.Errorf("unsafe alias path %q", rel)
	}
	if err := libraryDirError(root); err != nil {
		return nil, err
	}
	parts := strings.Split(rel, "/")
	cur := root
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		if err := libraryDirError(cur); err != nil {
			return nil, err
		}
	}
	return readLibraryRegular(filepath.Join(cur, parts[len(parts)-1]))
}
