# Installs destiny on Windows. Run in PowerShell:
#
#   irm https://raw.githubusercontent.com/bhumit070/destiny/main/install.ps1 | iex
#
# The binary goes to %LOCALAPPDATA%\Programs\destiny and that folder is added
# to your user PATH. Works with Windows PowerShell 5.1 and PowerShell 7+.

# Everything lives in a function: the script is usually run through
# Invoke-Expression, where `exit` would close the user's PowerShell window.
function Install-Destiny {
   Set-StrictMode -Version Latest
   $ErrorActionPreference = 'Stop'
   $ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest is very slow with the progress bar

   # Windows PowerShell 5.1 may default to TLS 1.0, which GitHub rejects.
   [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

   # The real OS architecture, even from an x64 PowerShell emulated on ARM.
   $arch = $null
   try {
      $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
   } catch {
      $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
   }
   $platform = switch ($arch.ToUpperInvariant()) {
      { $_ -in 'X64', 'AMD64' } { 'windows-amd64' }
      'ARM64' { 'windows-arm64' }
      default { $null }
   }
   if (-not $platform) {
      Write-Error "Unsupported architecture: $arch"
      return
   }

   $asset = "destiny-$platform.exe"
   $baseUrl = 'https://github.com/bhumit070/destiny/releases/latest/download'
   $installDir = Join-Path $env:LOCALAPPDATA 'Programs\destiny'
   $destination = Join-Path $installDir 'destiny.exe'
   $tmpFile = Join-Path $installDir ("destiny-{0}.tmp.exe" -f [Guid]::NewGuid().ToString('N'))

   Write-Host "downloading $asset..."
   New-Item -ItemType Directory -Force -Path $installDir | Out-Null
   try {
      try {
         Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/$asset" -OutFile $tmpFile
         $sums = (Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/checksums.txt").Content
      } catch {
         Write-Error "Download failed: no $asset binary in the latest release. ($($_.Exception.Message))"
         return
      }
      if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }

      # checksums.txt is sha256sum output: "<hex>  <name>"
      $expected = $null
      foreach ($line in $sums -split "`r?`n") {
         $fields = $line.Trim() -split '\s+'
         if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -eq $asset) {
            $expected = $fields[0].ToLowerInvariant()
            break
         }
      }
      if (-not $expected) {
         Write-Error "No checksum for $asset in the latest release; refusing to install."
         return
      }
      $actual = (Get-FileHash -Algorithm SHA256 -Path $tmpFile).Hash.ToLowerInvariant()
      if ($actual -ne $expected) {
         Write-Error "Checksum mismatch for ${asset}: the download is corrupt or was tampered with."
         return
      }

      # A running destiny.exe can't be overwritten, but it can be renamed.
      if (Test-Path $destination) {
         $old = "$destination.old"
         Remove-Item -Force $old -ErrorAction SilentlyContinue
         Move-Item -Force $destination $old
      }
      Move-Item -Force $tmpFile $destination
   } finally {
      Remove-Item -Force $tmpFile -ErrorAction SilentlyContinue
   }

   # Add the install folder to the user PATH. Read the raw registry value so
   # entries such as %USERPROFILE%\bin are kept unexpanded.
   $envKey = Get-Item -Path 'HKCU:\Environment'
   $userPath = $envKey.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
   $entries = @($userPath -split ';' | Where-Object { $_ -ne '' })
   if ($entries | Where-Object { $_.TrimEnd('\') -ieq $installDir }) {
      Write-Host 'PATH already contains destiny.'
   } else {
      $newPath = (@($entries) + $installDir) -join ';'
      Set-ItemProperty -Path 'HKCU:\Environment' -Name 'Path' -Value $newPath -Type ExpandString
      # Setting any user variable through .NET broadcasts WM_SETTINGCHANGE, so
      # terminals opened from now on (via Explorer) see the new PATH.
      [Environment]::SetEnvironmentVariable('DESTINY_INSTALL', '1', 'User')
      [Environment]::SetEnvironmentVariable('DESTINY_INSTALL', $null, 'User')
      Write-Host "Added $installDir to your PATH. Open a new terminal to use destiny."
   }
   if (-not (($env:Path -split ';') | Where-Object { $_.TrimEnd('\') -ieq $installDir })) {
      $env:Path = "$env:Path;$installDir" # this session too
   }

   & $destination -v
   Write-Host 'installation completed.'
}

Install-Destiny
