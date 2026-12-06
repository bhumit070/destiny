package config

import (
	"path"
	"strings"
	"testing"
)

func TestValuesHaveTrailingSlash(t *testing.T) {
	for extension, folder := range FolderGroups {
		if !strings.HasSuffix(folder, "/") {
			t.Errorf("Extension %s does not have a trailing slash in folder path", extension)
		}
	}
}

func TestFolderGroupsAreWellFormed(t *testing.T) {
	for extension, folder := range FolderGroups {
		if extension == "" || extension != strings.ToLower(extension) || strings.ContainsAny(extension, "./\\ ") {
			t.Errorf("extension %q must be lower-case, without dot, slash or space", extension)
		}
		if strings.HasPrefix(folder, "/") || strings.Contains(folder, "..") || strings.Contains(folder, "\\") ||
			path.Clean(folder)+"/" != folder {
			t.Errorf("extension %q: folder %q must be a clean relative path ending in /", extension, folder)
		}
	}
}

func TestExcludedFileListIsWellFormed(t *testing.T) {
	for key, value := range ExcludedFileList {
		if key != value {
			t.Errorf("ExcludedFileList[%q] = %q; key and value must match", key, value)
		}
		if strings.ContainsAny(key, "/\\") {
			t.Errorf("ExcludedFileList entry %q must be a file name, not a path", key)
		}
	}
}
