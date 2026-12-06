package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want options
	}{
		{"no args", nil, options{}},
		{"directory only", []string{"/tmp/x"}, options{directory: "/tmp/x", directoryWasSet: true}},
		{"flags before", []string{"-y", "-q", "dir"}, options{yes: true, quiet: true, directory: "dir", directoryWasSet: true}},
		{"flags after", []string{"dir", "-y", "-nfg"}, options{yes: true, noFolderGroups: true, directory: "dir", directoryWasSet: true}},
		{"combined short flags", []string{"-yq", "dir"}, options{yes: true, quiet: true, directory: "dir", directoryWasSet: true}},
		{"hyphen in path is not a flag", []string{"/tmp/my-yq"}, options{directory: "/tmp/my-yq", directoryWasSet: true}},
		{"hyphenated relative path", []string{"some-yolo-dir"}, options{directory: "some-yolo-dir", directoryWasSet: true}},
		{"terminator", []string{"-y", "--", "-yq"}, options{yes: true, directory: "-yq", directoryWasSet: true}},
		{"version", []string{"-v"}, options{showVersion: true}},
		{"update", []string{"-update"}, options{update: true}},
		{"update short", []string{"-u"}, options{update: true}},
		{"update combined", []string{"-yu"}, options{yes: true, update: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args, io.Discard)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseArgsErrors(t *testing.T) {
	for _, args := range [][]string{
		{"-x"},
		{"-ynfg"},
		{"a", "b"},
	} {
		if _, err := parseArgs(args, io.Discard); err == nil {
			t.Errorf("parseArgs(%q): expected an error", args)
		}
	}
}

func TestConfirm(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		input string
		yes   bool
		want  bool
	}{
		{"", false, false},   // EOF
		{"\n", false, false}, // just Enter -> default No
		{"n\n", false, false},
		{"y\n", false, true},
		{"YES\n", false, true},
		{"", true, true}, // -y skips the question
	}
	for _, tt := range tests {
		if got := confirm(dir, tt.yes, strings.NewReader(tt.input), io.Discard); got != tt.want {
			t.Errorf("confirm(input=%q, yes=%v) = %v, want %v", tt.input, tt.yes, got, tt.want)
		}
	}

	home, err := os.UserHomeDir()
	if err == nil && confirm(home, true, strings.NewReader("\n"), io.Discard) {
		t.Error("-y must not skip the question for the home directory")
	}
}

func TestExtensionFolder(t *testing.T) {
	cases := map[string]string{
		"a.PNG":      "png",
		"a.tar.gz":   "gz",
		"LICENSE":    "others",
		"trailing.":  "others",
		"Photo.JpEg": "jpeg",
	}
	for name, want := range cases {
		if got := extensionFolder(name); got != want {
			t.Errorf("extensionFolder(%q) = %q, want %q", name, got, want)
		}
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(filepath.Base(path)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindFilesSkipsHiddenSpecialAndExcluded(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "a.png"))
	touch(t, filepath.Join(dir, "b.PNG"))
	touch(t, filepath.Join(dir, "notes"))
	touch(t, filepath.Join(dir, "LICENSE"))
	touch(t, filepath.Join(dir, "requirements.txt"))
	touch(t, filepath.Join(dir, ".env"))
	touch(t, filepath.Join(dir, ".DS_Store"))
	touch(t, filepath.Join(dir, "package.json"))
	touch(t, filepath.Join(dir, "sub", "c.txt"))
	if err := os.Symlink(filepath.Join(dir, "sub"), filepath.Join(dir, "link-to-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "a.png"), filepath.Join(dir, "link.png")); err != nil {
		t.Fatal(err)
	}

	got, err := findFilesInDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range got {
		sort.Strings(names)
	}
	want := DirectoryFileList{
		"png":    {"a.png", "b.PNG"},
		"others": {"notes"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestApplyFolderGroups(t *testing.T) {
	got := applyFolderGroups(DirectoryFileList{
		"png":    {"a.png"},
		"txt":    {"b.txt"},
		"xyz":    {"c.xyz"},
		"others": {"notes"},
	})
	want := DirectoryFileList{
		"photos/png":    {"a.png"},
		"documents/txt": {"b.txt"},
		"xyz":           {"c.xyz"},
		"others":        {"notes"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAlterDirectoryDoesNotTouchWorkingDirectory(t *testing.T) {
	target := t.TempDir()
	cwd := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(oldWd) })

	touch(t, filepath.Join(target, "a.png"))
	touch(t, filepath.Join(target, "b.txt"))

	list, err := findFilesInDirectory(target)
	if err != nil {
		t.Fatal(err)
	}
	moved, errs := alterDirectory(target, applyFolderGroups(list))
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}

	entries, _ := os.ReadDir(cwd)
	if len(entries) != 0 {
		t.Errorf("working directory was modified: %v", entries)
	}
	for _, p := range []string{"photos/png/a.png", "documents/txt/b.txt"} {
		if _, err := os.Stat(filepath.Join(target, p)); err != nil {
			t.Errorf("expected %s: %v", p, err)
		}
	}
	if want := map[string]int{"photos/png": 1, "documents/txt": 1}; !reflect.DeepEqual(moved, want) {
		t.Errorf("moved = %v, want %v", moved, want)
	}
}

func TestAlterDirectoryNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	// Already-organised files that clash with the new ones.
	touch(t, filepath.Join(dir, "png", "a.png"))
	touch(t, filepath.Join(dir, "others", "notes"))
	// Three files that all land on png/a.png, plus one without extension.
	for _, name := range []string{"a.png", "a.PNG", "a.Png", "notes"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("new "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Case-insensitive filesystems (macOS default) collapse a.png/a.PNG/a.Png.
	entries, _ := os.ReadDir(dir)
	inputFiles := 0
	for _, e := range entries {
		if e.Type().IsRegular() {
			inputFiles++
		}
	}

	list, err := findFilesInDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	moved, errs := alterDirectory(dir, list)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}

	total := 0
	for _, n := range moved {
		total += n
	}
	if total != inputFiles {
		t.Errorf("moved %d files, want %d", total, inputFiles)
	}

	// Originals must be untouched, and every file must still exist.
	if b, _ := os.ReadFile(filepath.Join(dir, "png", "a.png")); string(b) != "a.png" {
		t.Errorf("png/a.png was overwritten: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "others", "notes")); string(b) != "notes" {
		t.Errorf("others/notes was overwritten: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "others", "notes_1")); err != nil {
		t.Errorf("expected others/notes_1: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "others", ".notes")); err == nil {
		t.Error("clashing file without extension became hidden")
	}
	pngs, _ := os.ReadDir(filepath.Join(dir, "png"))
	if len(pngs) != 1+(inputFiles-1) {
		t.Errorf("png/ has %d files, want %d", len(pngs), inputFiles)
	}
}

func TestAlterDirectoryReportsErrorsAndContinues(t *testing.T) {
	dir := t.TempDir()
	// A regular file named "txt" blocks creating the txt/ folder.
	touch(t, filepath.Join(dir, "a.txt"))
	touch(t, filepath.Join(dir, "b.png"))
	list := DirectoryFileList{"txt": {"a.txt"}, "png": {"b.png"}}
	touch(t, filepath.Join(dir, "txt"))

	moved, errs := alterDirectory(dir, list)
	if len(errs) != 1 {
		t.Fatalf("want 1 error, got %v", errs)
	}
	if moved["png"] != 1 || moved["txt"] != 0 {
		t.Errorf("moved = %v", moved)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Errorf("a.txt should have stayed in place: %v", err)
	}
}
