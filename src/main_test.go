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
		{"dry run", []string{"-dry-run", "dir"}, options{dryRun: true, directory: "dir", directoryWasSet: true}},
		{"dry run short", []string{"-n"}, options{dryRun: true}},
		{"dry run combined", []string{"-nq"}, options{dryRun: true, quiet: true}},
		{"nfg is not -n -f -g", []string{"-nfg"}, options{noFolderGroups: true}},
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
		want  bool
	}{
		{"", false},   // EOF
		{"\n", false}, // just Enter -> default No
		{"n\n", false},
		{"y\n", true},
		{"YES\n", true},
	}
	for _, tt := range tests {
		if got := confirm(dir, strings.NewReader(tt.input), io.Discard); got != tt.want {
			t.Errorf("confirm(input=%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestNeedsConfirmation(t *testing.T) {
	dir := t.TempDir()
	if !needsConfirmation(dir, false) {
		t.Error("without -y the user must be asked")
	}
	if needsConfirmation(dir, true) {
		t.Error("-y should skip the question")
	}
	if home, err := os.UserHomeDir(); err == nil && !needsConfirmation(home, true) {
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

func TestPlanMovesChangesNothing(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "a.png"))
	touch(t, filepath.Join(dir, "png", "a.png"))
	touch(t, filepath.Join(dir, "notes"))

	before := listTree(t, dir)
	list, err := findFilesInDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, errs := planMoves(dir, list)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if after := listTree(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("planning changed the directory:\nbefore %v\nafter  %v", before, after)
	}

	got := make(map[string]string)
	for _, m := range plan {
		got[m.Name] = m.Folder + "/" + m.Destination
	}
	want := map[string]string{"a.png": "png/a_1.png", "notes": "others/notes"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %v, want %v", got, want)
	}

	var out strings.Builder
	printPlan(&out, dir, plan)
	for _, s := range []string{"2 file(s)", "png/", "a.png -> a_1.png", "others/", "notes"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("printed plan is missing %q:\n%s", s, out.String())
		}
	}
}

func TestPlanReservesNamesWithinPlan(t *testing.T) {
	dir := t.TempDir()
	// Two different source names that map to the same destination name
	// (as happens with a.png and a.PNG on a case-sensitive filesystem).
	reserved := map[string]bool{}
	first, err := uniqueDestination(dir, "a.png", reserved)
	if err != nil {
		t.Fatal(err)
	}
	reserved[strings.ToLower(first)] = true
	second, err := uniqueDestination(dir, "A.PNG", reserved)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first) != "a.png" || filepath.Base(second) != "A_1.PNG" {
		t.Errorf("got %s and %s", first, second)
	}
}

func TestExecutePlanOnlyTouchesPlannedFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"keep.png", "gone.png", "swapped.png", "notes"} {
		touch(t, filepath.Join(dir, name))
	}
	list, err := findFilesInDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, errs := planMoves(dir, list)
	if len(errs) != 0 {
		t.Fatal(errs)
	}

	// While the user looks at the plan, the directory changes:
	touch(t, filepath.Join(dir, "new.png"))      // added
	touch(t, filepath.Join(dir, "new-file"))     // added, no extension
	os.Remove(filepath.Join(dir, "gone.png"))    // deleted
	os.Remove(filepath.Join(dir, "swapped.png")) // replaced by another file
	if err := os.WriteFile(filepath.Join(dir, "swapped.png"), []byte("different"), 0o644); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(dir, "png", "keep.png")) // planned name taken

	moved, skipped, errs := executePlan(dir, plan)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if want := map[string]int{"png": 1, "others": 1}; !reflect.DeepEqual(moved, want) {
		t.Errorf("moved = %v, want %v", moved, want)
	}
	if len(skipped) != 2 {
		t.Errorf("skipped = %v, want gone.png and swapped.png", skipped)
	}

	for _, p := range []string{"new.png", "new-file", "swapped.png", "png/keep.png", "png/keep_1.png", "others/notes"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("expected %s: %v", p, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "swapped.png")); string(b) != "different" {
		t.Errorf("the replacement swapped.png was touched: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "png", "keep.png")); string(b) != "keep.png" {
		t.Errorf("png/keep.png was overwritten: %q", b)
	}
}

func listTree(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestOrganizeConfirmationFlow(t *testing.T) {
	tests := []struct {
		name      string
		opts      options
		input     string
		wantMoved bool
		wantAsked bool
		wantText  string
	}{
		{"dry run, answer no", options{dryRun: true}, "n\n", false, true, "Dry run: nothing was changed."},
		{"dry run, just Enter", options{dryRun: true}, "\n", false, true, "Dry run: nothing was changed."},
		{"dry run, no input", options{dryRun: true}, "", false, true, "Dry run: nothing was changed."},
		{"dry run, answer yes", options{dryRun: true}, "y\n", true, true, "Moved 2 file(s)"},
		{"dry run ignores -y", options{dryRun: true, yes: true}, "", false, true, "Dry run: nothing was changed."},
		{"normal, answer no", options{}, "n\n", false, true, "Aborting"},
		{"normal, answer yes", options{}, "Y\n", true, true, "Moved 2 file(s)"},
		{"-y does not ask", options{yes: true}, "", true, false, "Moved 2 file(s)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			touch(t, filepath.Join(dir, "a.png"))
			touch(t, filepath.Join(dir, "notes"))

			var out, errOut strings.Builder
			code := organize(dir, tt.opts, strings.NewReader(tt.input), &out, &errOut)
			if code != 0 {
				t.Fatalf("exit code %d, stderr: %s", code, errOut.String())
			}

			_, statErr := os.Stat(filepath.Join(dir, "photos", "png", "a.png"))
			if moved := statErr == nil; moved != tt.wantMoved {
				t.Errorf("moved = %v, want %v\n%s", moved, tt.wantMoved, out.String())
			}
			if !tt.wantMoved {
				if got := listTree(t, dir); len(got) != 3 { // ".", a.png, notes
					t.Errorf("directory changed: %v", got)
				}
			}
			asked := strings.Contains(out.String(), "(y/N)")
			if asked != tt.wantAsked {
				t.Errorf("asked = %v, want %v\n%s", asked, tt.wantAsked, out.String())
			}
			listed := strings.Contains(out.String(), "will be moved")
			if listed != tt.wantAsked {
				t.Errorf("plan listed = %v, want %v", listed, tt.wantAsked)
			}
			if !strings.Contains(out.String(), tt.wantText) {
				t.Errorf("output missing %q:\n%s", tt.wantText, out.String())
			}
		})
	}
}
