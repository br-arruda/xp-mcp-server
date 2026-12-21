# Whether pre-commit and the three hooks of the records install and run on Windows, and how their output ends its lines.
$ErrorActionPreference = 'Continue'
$PSNativeCommandUseErrorActionPreference = $false

function Say($text) { "SPIKE-11: $text" }
function Run($label, [scriptblock]$command) {
  $took = Measure-Command { & $command 2>&1 | ForEach-Object { Say "[$label] $_" } }
  Say "[$label] exit=$LASTEXITCODE took=$([int]$took.TotalSeconds)s"
}

$source = (Get-Location).Path
go build -o (Join-Path $source 'spikes\windows\bin\probe.exe') ./spikes/windows/probe
$probe = Join-Path $source 'spikes\windows\bin\probe.exe'
Run 'pip install pre-commit' { pip install --quiet pre-commit }
Run 'pre-commit --version' { pre-commit --version }
Get-Command pre-commit -All | ForEach-Object { Say "pre-commit is $($_.Source)" }

$records = Join-Path $env:RUNNER_TEMP 'records'
New-Item -ItemType Directory -Force (Join-Path $records 'sample\it01') | Out-Null
git init --quiet $records
Copy-Item (Join-Path $source 'internal\gitstore\records.pre-commit-config.yaml') (Join-Path $records '.pre-commit-config.yaml')
Copy-Item (Join-Path $source 'internal\gitstore\records.markdownlint.yaml') (Join-Path $records '.markdownlint.yaml')
Set-Location $records
[IO.File]::WriteAllText((Join-Path $records 'sample\it01\S001.md'), "# A story`n`nAll well here.`n")
git add -A
Run 'pre-commit install-hooks' { pre-commit install-hooks }
& $probe pipe pre-commit run --color=never

# The key is put together here, so that no file of the repository holds a line that looks like one.
$begin = '-----BEGIN RSA ' + 'PRIVATE KEY-----'
[IO.File]::WriteAllText((Join-Path $records 'sample\it01\S002.md'), "# A story   `n`n`n`nSpaces at the end   `nand no end of line")
[IO.File]::WriteAllText((Join-Path $records 'sample\it01\S003.md'), "# A key`n`n$begin`n")
git add -A
& $probe pipe pre-commit run --color=never
git add -A
& $probe pipe pre-commit run --color=never

# As xp calls it under the lock: no configuration of git of the person, and no network.
$env:GIT_CONFIG_GLOBAL = 'NUL'
$env:GIT_CONFIG_NOSYSTEM = '1'
$env:GIT_ATTR_NOSYSTEM = '1'
$env:GIT_ALLOW_PROTOCOL = 'file'
$env:GOPROXY = 'off'
foreach ($name in 'http_proxy', 'https_proxy') { Set-Item "env:$name" 'http://127.0.0.1:1' }
Say 'from here on, with the environment that xp gives to pre-commit'
& $probe pipe pre-commit run --color=never
Run 'git status' { git status --porcelain }
