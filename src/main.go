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
	directory       string
	directoryWasSet bool
}

func main() {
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

	if !confirm(directory, opts.yes, os.Stdin, os.Stdout) {
		fmt.Println("Aborting")
		return
	}

	fileList, err := findFilesInDirectory(directory)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if !opts.noFolderGroups {
		fileList = applyFolderGroups(fileList)
	}

	moved, errs := alterDirectory(directory, fileList)
	for _, e := range errs {
		fmt.Fprintln(os.Stderr, "error:", e)
	}

	if !opts.quiet {
		showStats(moved, os.Stdout)
	}

	if len(errs) > 0 {
		os.Exit(1)
	}
}

// shortFlags are the single-letter flags that may be combined, e.g. -yq.
const shortFlags = "yqvu"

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

// confirm asks the user before touching the directory. The question is
// always asked for the home directory, even with -y. An empty answer or
// end of input means "no".
func confirm(directory string, yes bool, in io.Reader, out io.Writer) bool {
	if yes && !isHomeDirectory(directory) {
		return true
	}

	fmt.Fprintf(out, "Are you sure it will alter the files in %s? (y/N) ", directory)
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

// alterDirectory moves each file into its folder inside directory. It never
// overwrites an existing file: on a name clash the file gets a numbered
// suffix (name_1.ext, name_2.ext, ...). It returns how many files were
// actually moved into each folder, and every error it ran into; a failure
// for one file does not stop the others.
func alterDirectory(directory string, fileList DirectoryFileList) (map[string]int, []error) {
	moved := make(map[string]int)
	var errs []error

	for _, folder := range sortedKeys(fileList) {
		destinationFolder := filepath.Join(directory, filepath.FromSlash(folder))
		if err := os.MkdirAll(destinationFolder, 0o755); err != nil {
			errs = append(errs, fmt.Errorf("creating %s: %w", destinationFolder, err))
			continue
		}

		for _, name := range fileList[folder] {
			source := filepath.Join(directory, name)
			destination, err := uniqueDestination(destinationFolder, name)
			if err != nil {
				errs = append(errs, fmt.Errorf("moving %s: %w", source, err))
				continue
			}
			if err := os.Rename(source, destination); err != nil {
				errs = append(errs, fmt.Errorf("moving %s: %w", source, err))
				continue
			}
			moved[folder]++
		}
	}
	return moved, errs
}

// maxSuffix bounds the search for a free name so a pathological folder
// can't make us loop forever.
const maxSuffix = 100000

// uniqueDestination returns a path in folder for name that does not exist
// yet: folder/name if free, otherwise folder/stem_N.ext.
func uniqueDestination(folder, name string) (string, error) {
	candidate := filepath.Join(folder, name)
	if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate, nil
	} else if err != nil {
		return "", err
	}

	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i <= maxSuffix; i++ {
		candidate = filepath.Join(folder, stem+"_"+strconv.Itoa(i)+ext)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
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
