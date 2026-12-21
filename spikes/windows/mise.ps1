# What mise does on Windows with the lines that xp setup writes, and with a zip that holds xp.exe.
$ErrorActionPreference = 'Continue'
$PSNativeCommandUseErrorActionPreference = $false

function Say($text) { "SPIKE-08: $text" }
function Run($label, [scriptblock]$command) {
  & $command 2>&1 | ForEach-Object { Say "[$label] $_" }
  Say "[$label] exit=$LASTEXITCODE"
}

$release = Join-Path $env:RUNNER_TEMP 'release'
New-Item -ItemType Directory -Force $release | Out-Null
go build -o (Join-Path $release 'xp.exe') ./cmd/xp
Copy-Item README.md, LICENSE $release
$zip = Join-Path $env:RUNNER_TEMP 'xp_0.0.0_windows_amd64.zip'
Compress-Archive -Path (Join-Path $release '*') -DestinationPath $zip
$zipUrl = 'file:///' + ($zip -replace '\\', '/')
$exeUrl = 'file:///' + ((Join-Path $release 'xp.exe') -replace '\\', '/')
Say "mise version: $(mise --version)"
Say "the zip holds: $((Get-ChildItem $release).Name -join ', ')"

$written = @"
[tool_alias]
xp = "github:br-arruda/xp-mcp-server"

[settings]
minimum_release_age_excludes = ["xp"]

[tools.xp]
version = "latest"
bin = "xp"
"@

# The github backend refuses a url of a file, so the zip is served from this machine.
$server = Start-Process python -ArgumentList '-m', 'http.server', '8123', '--bind', '127.0.0.1', '--directory', $env:RUNNER_TEMP -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 3
$served = 'http://127.0.0.1:8123/xp_0.0.0_windows_amd64.zip'

$cases = [ordered]@{
  'github-with-a-url-over-http' = $written + "`n`n[tools.xp.platforms.windows-x64]`nurl = `"$served`"`n"
  'http-zip-over-http'          = "[tools.`"http:xp`"]`nversion = `"0.0.0`"`nurl = `"$served`"`nbin = `"xp`"`n"
}

foreach ($name in $cases.Keys) {
  $folder = Join-Path $env:RUNNER_TEMP "mise-$name"
  New-Item -ItemType Directory -Force $folder | Out-Null
  Set-Content -Path (Join-Path $folder 'mise.toml') -Value $cases[$name]
  Push-Location $folder
  # Each case starts with nothing installed, so that one does not answer for another.
  $env:MISE_DATA_DIR = Join-Path $env:RUNNER_TEMP "mise-data-$name"
  Run $name { mise trust }
  Run $name { mise install }
  Run $name { mise ls }
  Run $name { mise which xp }
  Run $name { mise exec -- xp --version }
  Run $name { mise bin-paths }
  Run $name { mise reshim }
  if (Test-Path $env:MISE_DATA_DIR) {
    Get-ChildItem -Recurse -Depth 5 $env:MISE_DATA_DIR | Where-Object { -not $_.PSIsContainer -or $_.LinkType } |
      ForEach-Object { Say "[$name] file $($_.FullName.Substring($env:MISE_DATA_DIR.Length)) $($_.LinkType) $($_.Target)" }
  }
  Pop-Location
}
Stop-Process -Id $server.Id -ErrorAction SilentlyContinue
