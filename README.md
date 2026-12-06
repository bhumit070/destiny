# Destiny

- Destiny is a file organization tool written in **Golang**. It automatically scans files in a given directory, creating folders based on their file extensions for efficient file management.

## Table of contents

- [Destiny](#destiny)
  - [Table of contents](#table-of-contents)
  - [Introduction](#introduction)
  - [Features](#features)
  - [Installation](#installation)
  - [Usage](#usage)
    - [What gets moved](#what-gets-moved)
    - [Arguments](#arguments)
  - [Development](#development)
  - [Contributing](#contributing)

## Introduction

- Destiny simplifies file organization by scanning a specified directory and placing files into folders based on their extensions. Say goodbye to messy directories and welcome a more organized file structure.

## Features

- Scans files in a given directory.
- Automatically organizes files into folders based on their extensions.
- Creates folders on the fly if they don't exist.

## Installation

To install this cli tool run the below command in your terminal

- For **mac** and **linux** users

```bash
curl https://raw.githubusercontent.com/bhumit070/destiny/main/install.sh | bash
```

- For **windows** users, in PowerShell

```powershell
irm https://raw.githubusercontent.com/bhumit070/destiny/main/install.ps1 | iex
```

This installs `destiny.exe` to `%LOCALAPPDATA%\Programs\destiny`, checks it against the release's SHA-256 checksums and adds that folder to your user `PATH`. Open a new terminal afterwards.

## Usage

```bash
destiny [flags] [PATH_TO_DIRECTORY]
```

- If no directory is passed it will use the current directory.
- Flags can go before or after the directory. Single-letter flags can be combined (`-yq`).
- Use `--` before a directory whose name starts with `-` (e.g. `destiny -y -- -my-dir`).

### What gets moved

- Only regular files directly inside the directory. Sub-directories, symlinks, hidden files (dotfiles such as `.env` or `.DS_Store`) and well-known project files (`package.json`, `go.mod`, `README.md`, ...) are left where they are.
- Files without an extension go to `others/`.
- Existing files are never overwritten: if the destination name is taken, the file gets a numbered suffix (`photo_1.png`, `photo_2.png`, ...).
- Before asking for confirmation, destiny lists every file it will move. Only those files are moved: files added while the question is open are left alone, and listed files that were deleted or replaced in the meantime are skipped and reported. With `-y` the list is not shown.
- If a file can't be moved, destiny reports it, carries on with the rest, and exits with status 1.

### Arguments

| Flag | Description                                                                                         |
| :--- | :-------------------------------------------------------------------------------------------------- |
| -y   | Don't ask for confirmation before proceeding (it is still asked when the directory is your home directory) |
| -q   | Don't show how many files were moved                                                                |
| -nfg | Don't use folder groups, e.g. put PNGs in `png/` instead of `photos/png/`                            |
| -n, -dry-run | Show which files would be moved where, then ask whether to go ahead: `y` moves exactly those files, anything else exits without changing anything. Always asks, even with `-y` |
| -v   | Print the version                                                                                   |
| -u, -update | Update destiny to the latest release. The download is checked against the release's SHA-256 checksums before it replaces the installed binary |

## Development

```bash
make build      # builds bin/destiny for this machine
make test       # go vet + go test
make build_all  # release binaries for linux, macOS and windows
```

Pushing to `main` releases a new patch version automatically (`.github/workflows/release.yml`) when the code, `go.mod`/`go.sum` or the `Makefile` changed. Put `[release:minor]` or `[release:major]` in the commit message for a bigger bump, or run the workflow by hand from the Actions tab.

## Contributing

- Fork the repository.
- Create a new branch for your feature or bug fix.
- Make your changes and submit a pull request.
