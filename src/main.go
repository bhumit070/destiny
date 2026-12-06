package main

import (
	"bhumit070/destiny/src/config"
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// DirectoryFileList maps a destination folder (relative to the target
// directory) to the names of the files that should be moved into it.
type DirectoryFileList = map[string][]string

type options struct {
	yes             bool
	quiet           bool
	noFolderGroups  bool
	showVersion     bool
	update          bool
	dryRun          bool
	directory       string
	directoryWasSet bool
}

func main() {
	removeOldBinary()

	opts, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		// parseArgs has already printed the error and usage.
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	if opts.showVersion {
		fmt.Println("destiny", version)
		return
	}

	if opts.update {
		if err := runUpdate(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "update failed:", err)
			os.Exit(1)
		}
		return
	}

	directory, err := resolveDirectory(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	os.Exit(organize(directory, opts, os.Stdin, os.Stdout, os.Stderr))
}

// organize scans directory, shows the plan when needed, asks for
// confirmation when needed, and moves exactly the planned files. It returns
// the process exit code.
//
// The plan is shown and the user is asked first:
//   - with -dry-run, always (even with -y): "n" exits without changes,
//     "y" moves the listed files;
//   - otherwise unless -y was given (and always for the home directory).
//
// An empty answer or end of input means "no".
func organize(directory string, opts options, in io.Reader, out, errOut io.Writer) int {
	fileList, err := findFilesInDirectory(directory)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !opts.noFolderGroups {
		fileList = applyFolderGroups(fileList)
	}

	// Decide every move up front. Only the files in this plan are touched
	// later, however long the user takes to confirm.
	plan, errs := planMoves(directory, fileList)
	for _, e := range errs {
		fmt.Fprintln(errOut, "error:", e)
	}
	exitCode := func() int {
		if len(errs) > 0 {
			return 1
		}
		return 0
	}

	if len(plan) == 0 {
		fmt.Fprintln(out, "No files to move")
		return exitCode()
	}

	if opts.dryRun || needsConfirmation(directory, opts.yes) {
		printPlan(out, directory, plan)
		if !confirm(directory, in, out) {
			if opts.dryRun {
				fmt.Fprintln(out, "Dry run: nothing was changed.")
			} else {
				fmt.Fprintln(out, "Aborting")
			}
			return exitCode()
		}
	}

	moved, skipped, execErrs := executePlan(directory, plan)
	errs = append(errs, execErrs...)
	for _, s := range skipped {
		fmt.Fprintln(errOut, "skipped:", s)
	}
	for _, e := range execErrs {
		fmt.Fprintln(errOut, "error:", e)
	}

	if !opts.quiet {
		showStats(moved, out)
	}
	return exitCode()
}

// shortFlags are the single-letter flags that may be combined, e.g. -yq.
const shortFlags = "yqvun"

// parseArgs parses flags and the optional directory argument. Flags may
// appear before or after the directory, and single-letter flags may be
// combined (-yq). Use "--" before a directory whose name starts with "-".
func parseArgs(args []string, output io.Writer) (options, error) {
	var opts options

	fs := flag.NewFlagSet("destiny", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&opts.yes, "y", false, "do not ask for confirmation (still asked for the home directory)")
	fs.BoolVar(&opts.quiet, "q", false, "do not print the summary of moved files")
	fs.BoolVar(&opts.noFolderGroups, "nfg", false, "do not group folders into categories (photos/, code/, ...)")
	fs.BoolVar(&opts.showVersion, "v", false, "print version and exit")
	fs.BoolVar(&opts.update, "update", false, "update destiny to the latest release and exit")
	fs.BoolVar(&opts.update, "u", false, "shorthand for -update")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "show which files would be moved where, then ask whether to move them (even with -y)")
	fs.BoolVar(&opts.dryRun, "n", false, "shorthand for -dry-run")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: destiny [flags] [DIRECTORY]")
		fs.PrintDefaults()
	}

	expanded := expandCombinedFlags(args)
	remaining := expanded
	var positional []string
	for {
		if err := fs.Parse(remaining); err != nil {
			return opts, err
		}
		remaining = fs.Args()
		if len(remaining) == 0 {
			break
		}
		// A "--" terminator makes everything after it positional.
		if consumedTerminator(remaining, expanded) {
			positional = append(positional, remaining...)
			break
		}
		positional = append(positional, remaining[0])
		remaining = remaining[1:]
	}

	if len(positional) > 1 {
		err := fmt.Errorf("expected at most one directory, got %d: %s", len(positional), strings.Join(positional, ", "))
		fmt.Fprintln(fs.Output(), err)
		fs.Usage()
		return opts, err
	}
	if len(positional) == 1 {
		opts.directory = positional[0]
		opts.directoryWasSet = true
	}
	return opts, nil
}

// consumedTerminator reports whether flag parsing stopped because of a "--"
// argument (flag.Parse drops it, so look for it in the original args).
func consumedTerminator(remaining, original []string) bool {
	consumed := len(original) - len(remaining)
	return consumed > 0 && original[consumed-1] == "--"
}

// expandCombinedFlags turns "-yq" into "-y", "-q". Only arguments made up
// entirely of known short flags are expanded; everything else is left alone.
func expandCombinedFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			return append(out, args[i:]...)
		}
		body := strings.TrimPrefix(arg, "-")
		if len(arg) > 2 && arg[0] == '-' && arg[1] != '-' && strings.Trim(body, shortFlags) == "" {
			for _, c := range body {
				out = append(out, "-"+string(c))
			}
			continue
		}
		out = append(out, arg)
	}
	return out
}

func resolveDirectory(opts options) (string, error) {
	directory := opts.directory
	if !opts.directoryWasSet {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		directory = wd
	}
	if directory == "" {
		return "", errors.New("no directory given")
	}

	abs, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", directory)
	}
	return abs, nil
}

// needsConfirmation reports whether to ask before moving files: always,
// unless -y was given, and even with -y for the home directory.
func needsConfirmation(directory string, yes bool) bool {
	return !yes || isHomeDirectory(directory)
}

// confirm asks the user whether to go ahead. An empty answer or end of
// input means "no".
func confirm(directory string, in io.Reader, out io.Writer) bool {
	fmt.Fprintf(out, "Move these files in %s? (y/N) ", directory)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		fmt.Fprintln(out)
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

func isHomeDirectory(directory string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		// Be safe: if we can't tell, treat it as the home directory.
		return true
	}
	homeAbs, err := filepath.Abs(home)
	if err != nil {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(homeAbs); err == nil {
		homeAbs = resolved
	}
	if resolved, err := filepath.EvalSymlinks(directory); err == nil {
		directory = resolved
	}
	return filepath.Clean(directory) == filepath.Clean(homeAbs)
}

// findFilesInDirectory groups the regular, non-hidden files of directory by
// their lower-cased extension. Directories, symlinks, other special files,
// dotfiles and the files in config.ExcludedFileList are left in place.
func findFilesInDirectory(directory string) (DirectoryFileList, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}

	fileList := make(DirectoryFileList)
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if _, excluded := config.ExcludedFileList[name]; excluded {
			continue
		}

		folder := extensionFolder(name)
		fileList[folder] = append(fileList[folder], name)
	}
	return fileList, nil
}

// extensionFolder returns the folder name for a file: its lower-cased
// extension without the dot, or "others" if it has none.
func extensionFolder(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if ext == "" {
		return "others"
	}
	return ext
}

// applyFolderGroups returns a new list in which extensions that belong to a
// category are nested under it, e.g. "png" becomes "photos/png".
func applyFolderGroups(fileList DirectoryFileList) DirectoryFileList {
	grouped := make(DirectoryFileList, len(fileList))
	for folder, names := range fileList {
		if group, ok := config.FolderGroups[folder]; ok {
			folder = group + folder
		}
		grouped[folder] = append(grouped[folder], names...)
	}
	return grouped
}

// plannedMove is one file move decided by a scan. info is what the file
// looked like when it was scanned, so executePlan can tell if it has since
// been deleted or replaced by a different file with the same name.
type plannedMove struct {
	Name        string // file name in the target directory
	Folder      string // destination folder, relative, "/"-separated
	Destination string // file name inside Folder (differs from Name on clashes)
	info        os.FileInfo
}

// planMoves decides where every file in fileList goes, without changing
// anything on disk. Clashes with existing files, and with other files in
// the same plan, get a numbered suffix. Files that can't be planned (for
// example because a regular file blocks the destination folder) are left
// out of the plan and reported as errors.
func planMoves(directory string, fileList DirectoryFileList) ([]plannedMove, []error) {
	var plan []plannedMove
	var errs []error
	// Lower-cased so two names that differ only in case never collide on a
	// case-insensitive filesystem.
	reserved := make(map[string]bool)

	for _, folder := range sortedKeys(fileList) {
		names := append([]string(nil), fileList[folder]...)
		sort.Strings(names)
		destinationFolder := filepath.Join(directory, filepath.FromSlash(folder))

		for _, name := range names {
			source := filepath.Join(directory, name)
			info, err := os.Lstat(source)
			if err != nil {
				errs = append(errs, fmt.Errorf("reading %s: %w", source, err))
				continue
			}
			destination, err := uniqueDestination(destinationFolder, name, reserved)
			if err != nil {
				errs = append(errs, fmt.Errorf("planning %s: %w", source, err))
				continue
			}
			reserved[strings.ToLower(destination)] = true
			plan = append(plan, plannedMove{
				Name:        name,
				Folder:      folder,
				Destination: filepath.Base(destination),
				info:        info,
			})
		}
	}
	return plan, errs
}

// executePlan moves exactly the files in plan and nothing else: files that
// appeared after the scan are never touched. A planned file that has since
// been deleted, or replaced by a different file with the same name, is
// skipped. Existing files are never overwritten: if the planned name was
// taken in the meantime, a new numbered name is picked. A failure for one
// file does not stop the others.
func executePlan(directory string, plan []plannedMove) (moved map[string]int, skipped []string, errs []error) {
	moved = make(map[string]int)
	for _, m := range plan {
		source := filepath.Join(directory, m.Name)
		current, err := os.Lstat(source)
		if errors.Is(err, os.ErrNotExist) {
			skipped = append(skipped, m.Name+": no longer exists")
			continue
		} else if err != nil {
			errs = append(errs, fmt.Errorf("reading %s: %w", source, err))
			continue
		}
		if !os.SameFile(m.info, current) || !current.Mode().IsRegular() {
			skipped = append(skipped, m.Name+": replaced by a different file since the scan")
			continue
		}

		destinationFolder := filepath.Join(directory, filepath.FromSlash(m.Folder))
		if err := os.MkdirAll(destinationFolder, 0o755); err != nil {
			errs = append(errs, fmt.Errorf("creating %s: %w", destinationFolder, err))
			continue
		}
		destination := filepath.Join(destinationFolder, m.Destination)
		if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
			destination, err = uniqueDestination(destinationFolder, m.Name, nil)
			if err != nil {
				errs = append(errs, fmt.Errorf("moving %s: %w", source, err))
				continue
			}
		}
		if err := os.Rename(source, destination); err != nil {
			errs = append(errs, fmt.Errorf("moving %s: %w", source, err))
			continue
		}
		moved[m.Folder]++
	}
	return moved, skipped, errs
}

// alterDirectory plans and immediately executes the moves for fileList.
func alterDirectory(directory string, fileList DirectoryFileList) (map[string]int, []error) {
	plan, errs := planMoves(directory, fileList)
	moved, _, execErrs := executePlan(directory, plan)
	return moved, append(errs, execErrs...)
}

// printPlan lists every planned move, grouped by destination folder.
func printPlan(out io.Writer, directory string, plan []plannedMove) {
	fmt.Fprintf(out, "%d file(s) in %s will be moved:\n", len(plan), directory)
	lastFolder := ""
	for _, m := range plan {
		if m.Folder != lastFolder {
			fmt.Fprintf(out, "  %s/\n", m.Folder)
			lastFolder = m.Folder
		}
		if m.Destination == m.Name {
			fmt.Fprintf(out, "    %s\n", m.Name)
		} else {
			fmt.Fprintf(out, "    %s -> %s (name already taken)\n", m.Name, m.Destination)
		}
	}
}

// maxSuffix bounds the search for a free name so a pathological folder
// can't make us loop forever.
const maxSuffix = 100000

// uniqueDestination returns a path in folder for name that neither exists
// nor is in reserved (lower-cased paths): folder/name if free, otherwise
// folder/stem_N.ext.
func uniqueDestination(folder, name string, reserved map[string]bool) (string, error) {
	free := func(candidate string) (bool, error) {
		if reserved[strings.ToLower(candidate)] {
			return false, nil
		}
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, err
	}

	candidate := filepath.Join(folder, name)
	if ok, err := free(candidate); ok || err != nil {
		return candidate, err
	}

	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i <= maxSuffix; i++ {
		candidate = filepath.Join(folder, stem+"_"+strconv.Itoa(i)+ext)
		if ok, err := free(candidate); ok || err != nil {
			return candidate, err
		}
	}
	return "", fmt.Errorf("no free name for %s in %s", name, folder)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var baseStyle = lipgloss.NewStyle().
	BorderStyle(lipgloss.NormalBorder()).
	BorderForeground(lipgloss.Color("240"))

// showStats prints a table of how many files were moved into each folder.
func showStats(moved map[string]int, out io.Writer) {
	total := 0
	width := len("Folder")
	var rows []table.Row
	for _, folder := range sortedKeys(moved) {
		total += moved[folder]
		width = max(width, len(folder))
		rows = append(rows, table.Row{folder, strconv.Itoa(moved[folder])})
	}

	if total == 0 {
		fmt.Fprintln(out, "No files moved")
		return
	}

	styles := table.DefaultStyles()
	styles.Selected = lipgloss.NewStyle()

	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Folder", Width: width + 2},
			{Title: "Moved Count", Width: len("Moved Count") + 2},
		}),
		table.WithRows(rows),
		table.WithHeight(len(rows)),
		table.WithStyles(styles),
	)

	fmt.Fprintln(out, baseStyle.Render(t.View()))
	fmt.Fprintf(out, "Moved %d file(s)\n", total)
}
