#!/bin/bash
set -euo pipefail

# Pick the shell startup file to add destiny to PATH.
shellFile=""
if [ -n "$("${SHELL:-/bin/bash}" -c 'echo $ZSH_VERSION' 2>/dev/null)" ]; then
   shellFile=".zshrc"
elif [ -n "$("${SHELL:-/bin/bash}" -c 'echo $BASH_VERSION' 2>/dev/null)" ]; then
   shellFile=".bashrc"
else
   shellFile=".profile"
fi

platform=""
case "$OSTYPE" in
linux-gnu* | linux-musl* | linux*)
   case "$(uname -m)" in
   x86_64 | amd64) platform="linux-amd64" ;;
   aarch64 | arm64) platform="linux-arm64" ;;
   esac
   ;;
darwin*)
   # The CPU brand is reported correctly even when running under Rosetta.
   if [[ $(sysctl -n machdep.cpu.brand_string) == *"Apple"* ]]; then
      platform="darwin-arm64"
   else
      platform="darwin-amd64"
   fi
   ;;
esac

if [ -z "$platform" ]; then
   echo "Unsupported platform: $OSTYPE $(uname -m)" >&2
   exit 1
fi

downloadableUrl="https://github.com/bhumit070/destiny/releases/latest/download/destiny-$platform"
installDir="$HOME/.destiny"
destinationPath="$installDir/destiny"

echo "downloading destiny-$platform..."
mkdir -p "$installDir"
tmpFile="$(mktemp "$installDir/destiny.XXXXXX")"
trap 'rm -f "$tmpFile"' EXIT
if ! curl -f -# -L "$downloadableUrl" -o "$tmpFile"; then
   echo "Download failed: no destiny-$platform binary in the latest release." >&2
   exit 1
fi
chmod +x "$tmpFile"
mv "$tmpFile" "$destinationPath"
trap - EXIT

command='export PATH=$PATH:$HOME/.destiny'
rcFile="$HOME/$shellFile"
if [ -f "$rcFile" ] && grep -qF "$command" "$rcFile"; then
   echo "PATH already set in $rcFile."
else
   echo "$command" >>"$rcFile"
   echo "Added destiny to PATH in $rcFile. Restart your shell or run: source $rcFile"
fi

echo "installation completed."
