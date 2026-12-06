package config

// ExcludedFileList holds file names (exact, case-sensitive) that destiny
// never moves. Dotfiles and directories are always skipped anyway, so new
// entries only need to be visible files such as project manifests.
var ExcludedFileList = map[string]string{
	// node related files
	"package.json":        "package.json",
	"package-lock.json":   "package-lock.json",
	"yarn.lock":           "yarn.lock",
	"node_modules":        "node_modules",
	"npm-debug.log":       "npm-debug.log",
	"yarn-error.log":      "yarn-error.log",
	"pnpm-debug.log":      "pnpm-debug.log",
	"pnpm-lock.yaml":      "pnpm-lock.yaml",
	"pnpmfile.js":         "pnpmfile.js",
	"pnpm-workspace.yaml": "pnpm-workspace.yaml",
	"bun.lock":            "bun.lock",
	"bun.lockb":           "bun.lockb",
	"deno.json":           "deno.json",
	"deno.jsonc":          "deno.jsonc",
	"deno.lock":           "deno.lock",
	"tsconfig.json":       "tsconfig.json",
	"jsconfig.json":       "jsconfig.json",
	"turbo.json":          "turbo.json",
	"lerna.json":          "lerna.json",
	"nx.json":             "nx.json",

	// JS tooling config
	"vite.config.js":       "vite.config.js",
	"vite.config.ts":       "vite.config.ts",
	"vite.config.mjs":      "vite.config.mjs",
	"next.config.js":       "next.config.js",
	"next.config.mjs":      "next.config.mjs",
	"next.config.ts":       "next.config.ts",
	"webpack.config.js":    "webpack.config.js",
	"babel.config.js":      "babel.config.js",
	"eslint.config.js":     "eslint.config.js",
	"eslint.config.mjs":    "eslint.config.mjs",
	"jest.config.js":       "jest.config.js",
	"jest.config.ts":       "jest.config.ts",
	"vitest.config.ts":     "vitest.config.ts",
	"tailwind.config.js":   "tailwind.config.js",
	"tailwind.config.ts":   "tailwind.config.ts",
	"postcss.config.js":    "postcss.config.js",
	"postcss.config.mjs":   "postcss.config.mjs",
	"svelte.config.js":     "svelte.config.js",
	"nuxt.config.ts":       "nuxt.config.ts",
	"astro.config.mjs":     "astro.config.mjs",
	"playwright.config.ts": "playwright.config.ts",

	// python
	"requirements.txt":     "requirements.txt",
	"requirements-dev.txt": "requirements-dev.txt",
	"pyproject.toml":       "pyproject.toml",
	"setup.py":             "setup.py",
	"setup.cfg":            "setup.cfg",
	"Pipfile":              "Pipfile",
	"Pipfile.lock":         "Pipfile.lock",
	"poetry.lock":          "poetry.lock",
	"uv.lock":              "uv.lock",
	"tox.ini":              "tox.ini",
	"manage.py":            "manage.py",

	// rust
	"Cargo.toml": "Cargo.toml",
	"Cargo.lock": "Cargo.lock",

	// ruby
	"Gemfile":      "Gemfile",
	"Gemfile.lock": "Gemfile.lock",
	"Rakefile":     "Rakefile",

	// php
	"composer.json": "composer.json",
	"composer.lock": "composer.lock",

	// java / kotlin
	"pom.xml":             "pom.xml",
	"build.gradle":        "build.gradle",
	"build.gradle.kts":    "build.gradle.kts",
	"settings.gradle":     "settings.gradle",
	"settings.gradle.kts": "settings.gradle.kts",
	"gradle.properties":   "gradle.properties",
	"gradlew":             "gradlew",
	"gradlew.bat":         "gradlew.bat",

	// dart / flutter
	"pubspec.yaml": "pubspec.yaml",
	"pubspec.lock": "pubspec.lock",

	// elixir
	"mix.exs":  "mix.exs",
	"mix.lock": "mix.lock",

	// swift
	"Package.swift":    "Package.swift",
	"Package.resolved": "Package.resolved",
	"Podfile":          "Podfile",
	"Podfile.lock":     "Podfile.lock",

	// git
	".gitignore": ".gitignore",

	// zsh
	".zshrc":       ".zshrc",
	".zsh_history": ".zsh_history",
	".zprofile":    ".zprofile",
	".zcompdump":   ".zcompdump",

	// bash
	".bashrc":       ".bashrc",
	".bash_history": ".bash_history",
	".bash_profile": ".bash_profile",

	// vim
	".vimrc":   ".vimrc",
	".viminfo": ".viminfo",
	".vim":     ".vim",

	// tmux
	".tmux.conf":       ".tmux.conf",
	".tmux.conf.local": ".tmux.conf.local",
	".tmux":            ".tmux",
	".tmuxinator":      ".tmuxinator",

	// go
	"go.mod":      "go.mod",
	"go.sum":      "go.sum",
	"go.work":     "go.work",
	"go.work.sum": "go.work.sum",

	// build tools
	"Makefile":       "Makefile",
	"makefile":       "makefile",
	"GNUmakefile":    "GNUmakefile",
	"CMakeLists.txt": "CMakeLists.txt",
	"Justfile":       "Justfile",
	"justfile":       "justfile",
	"Taskfile.yml":   "Taskfile.yml",
	"Procfile":       "Procfile",
	"Vagrantfile":    "Vagrantfile",
	"Brewfile":       "Brewfile",
	"flake.nix":      "flake.nix",
	"flake.lock":     "flake.lock",

	// docker
	"Dockerfile":          "Dockerfile",
	"docker-compose.yml":  "docker-compose.yml",
	"docker-compose.yaml": "docker-compose.yaml",
	"compose.yml":         "compose.yml",
	"compose.yaml":        "compose.yaml",

	// project docs
	"README.md":          "README.md",
	"README":             "README",
	"README.txt":         "README.txt",
	"LICENSE.md":         "LICENSE.md",
	"LICENSE":            "LICENSE",
	"LICENSE.txt":        "LICENSE.txt",
	"CHANGELOG.md":       "CHANGELOG.md",
	"CONTRIBUTING.md":    "CONTRIBUTING.md",
	"CODE_OF_CONDUCT.md": "CODE_OF_CONDUCT.md",
	"SECURITY.md":        "SECURITY.md",
	"AUTHORS":            "AUTHORS",
	"NOTICE":             "NOTICE",
	"CLAUDE.md":          "CLAUDE.md",
	"AGENTS.md":          "AGENTS.md",

	// OS files
	"Thumbs.db":   "Thumbs.db",
	"desktop.ini": "desktop.ini",
}
