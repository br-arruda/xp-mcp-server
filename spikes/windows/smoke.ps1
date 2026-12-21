# The first commands of a person, with the xp built for Windows, the git of the machine and a home of their own.
$ErrorActionPreference = 'Continue'
$PSNativeCommandUseErrorActionPreference = $false

$xp = Join-Path (Get-Location) 'spikes\windows\bin\xp.exe'
$person = Join-Path $env:RUNNER_TEMP 'home of a person'
$repository = Join-Path $env:RUNNER_TEMP 'code of a person'
New-Item -ItemType Directory -Force $person, $repository | Out-Null
$env:USERPROFILE = $person
$env:XP_HOST = 'runner'
$env:GIT_AUTHOR_NAME = 'spike'; $env:GIT_AUTHOR_EMAIL = 'spike@example.com'
$env:GIT_COMMITTER_NAME = 'spike'; $env:GIT_COMMITTER_EMAIL = 'spike@example.com'
git init --quiet $repository
Set-Location $repository
git commit --quiet --allow-empty --message start

function Xp {
  "SPIKE-13: > xp $($args -join ' ')   (HOME=$env:HOME)"
  & $xp @args 2>&1 | ForEach-Object { "SPIKE-13:   $_" }
  "SPIKE-13:   exit=$LASTEXITCODE"
}

Xp --version
Xp show settings
Xp setup --decline-hooks
Xp list projects
Xp create project sample
Xp create iteration --title First
Xp create story --title One --iteration 1
Xp backlog

"SPIKE-13: from here on with HOME set to the same folder"
$env:HOME = $person
Xp show settings
Xp setup --decline-hooks
Xp list projects
Xp create project sample
Xp create iteration --title First
Xp create story --title One --iteration 1
Xp backlog
Xp check
Get-ChildItem -Force -Recurse -Depth 4 $person | Where-Object { $_.FullName -notmatch '\\\.git\\' } | Select-Object -First 60 | ForEach-Object { "SPIKE-13: file $($_.FullName.Substring($person.Length)) $($_.LinkType)" }
