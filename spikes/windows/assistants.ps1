# Where Claude Code and Codex keep their files on Windows, with no account: only what writes configuration.
param([string]$what)
$ErrorActionPreference = 'Continue'
$PSNativeCommandUseErrorActionPreference = $false

function Say($text) { "SPIKE-09: $text" }
function Run($label, [scriptblock]$command) {
  & $command 2>&1 | ForEach-Object { Say "[$label] $_" }
  Say "[$label] exit=$LASTEXITCODE"
}

$project = Join-Path $env:RUNNER_TEMP 'My Project'
if (-not (Test-Path $project)) {
  New-Item -ItemType Directory -Force $project | Out-Null
  git init --quiet $project
}
Set-Location $project
Say "the project is $project; USERPROFILE=$env:USERPROFILE HOME=$env:HOME CLAUDE_CONFIG_DIR=$env:CLAUDE_CONFIG_DIR CODEX_HOME=$env:CODEX_HOME"

switch ($what) {
  'claude' {
    Run 'claude --version' { claude --version }
    Run 'claude mcp add --scope user' { claude mcp add --scope user spike-user -- xp mcp }
    Run 'claude mcp add --scope local' { claude mcp add --scope local spike-local -- xp mcp }
    Run 'claude mcp add --scope project' { claude mcp add --scope project spike-project -- xp mcp }
    Run 'claude mcp add with a full path' { claude mcp add --scope user spike-path -- 'C:\Program Files\xp\xp.exe' mcp }
    Run 'claude mcp get' { claude mcp get spike-user }
  }
  'codex' {
    Run 'codex --version' { codex --version }
    Run 'codex mcp add' { codex mcp add spike-codex -- xp mcp }
    Run 'codex mcp add with a full path' { codex mcp add spike-path -- 'C:\Program Files\xp\xp.exe' mcp }
    Run 'codex mcp list' { codex mcp list }
  }
  'show' {
    node (Join-Path $PSScriptRoot 'show-claude.js')
    foreach ($file in (Join-Path $project '.mcp.json'), (Join-Path $env:USERPROFILE '.codex\config.toml'), (Join-Path $env:USERPROFILE '.claude\settings.json')) {
      if (Test-Path $file) { Get-Content $file | ForEach-Object { Say "[$file] $_" } } else { Say "there is no $file" }
    }
    foreach ($root in $env:USERPROFILE, $env:APPDATA, $env:LOCALAPPDATA, $project) {
      Get-ChildItem -Force $root -ErrorAction SilentlyContinue | Where-Object { $_.Name -match 'claude|codex|anthropic|openai|\.agents|\.mcp' } | ForEach-Object {
        Say "found $($_.FullName)"
        if ($_.PSIsContainer) { Get-ChildItem -Force -Recurse -Depth 2 $_.FullName -ErrorAction SilentlyContinue | Select-Object -First 40 | ForEach-Object { Say "  holds $($_.FullName)" } }
      }
    }
  }
}
