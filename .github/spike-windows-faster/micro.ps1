# Spike: the cost of one start of git on this runner, by the way it is started and with which settings, 100 starts each.
# A relay is a small Go program that starts git and waits for it, as the stand-in of the tests does on Windows.
param([string] $Label)
$ErrorActionPreference = 'Continue'
$dir = Join-Path $env:RUNNER_TEMP 'micro'
New-Item -ItemType Directory -Force $dir | Out-Null
Set-Content (Join-Path $dir 'relay.go') @'
package main

import (
	"os"
	"os/exec"
)

func main() {
	cmd := exec.Command(os.Args[1], os.Args[2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}
'@
Push-Location $dir
go mod init relay *> $null
go build -o relay.exe . 
Pop-Location
$relay = Join-Path $dir 'relay.exe'
$onPath = (Get-Command git).Source
$installation = Split-Path (Split-Path $onPath)
$candidates = [ordered]@{ 'path' = $onPath; 'cmd' = Join-Path $installation 'cmd\git.exe' }
foreach ($inner in 'mingw64\bin\git.exe', 'clangarm64\bin\git.exe') {
  $whole = Join-Path $installation $inner
  if (Test-Path $whole) { $candidates['inner'] = $whole }
}
"git on the PATH: $onPath; $(git --version); installation: $installation"
$candidates.GetEnumerator() | ForEach-Object { "  $($_.Key): $($_.Value) exists=$(Test-Path $_.Value)" }
$repo = Join-Path $dir 'repo'
& $onPath init --quiet $repo
1..20 | ForEach-Object { Set-Content (Join-Path $repo "f$_.md") "line $_" }
& $onPath -C $repo add .
& $onPath -C $repo -c user.name=a -c user.email=a@b commit --quiet -m start
function Ms([scriptblock] $block) {
  & $block; & $block
  $watch = [Diagnostics.Stopwatch]::StartNew()
  for ($i = 0; $i -lt 100; $i++) { & $block }
  $watch.Stop()
  [math]::Round($watch.Elapsed.TotalMilliseconds / 100, 1)
}
$results = [ordered]@{}
foreach ($c in $candidates.GetEnumerator()) {
  $git = $c.Value
  if (-not (Test-Path $git)) { continue }
  $results["version-$($c.Key)"] = Ms { & $git --version > $null }
  $results["relay-$($c.Key)"] = Ms { & $relay $git --version > $null }
  $results["status-$($c.Key)"] = Ms { & $git -C $repo status --porcelain > $null }
}
$results['status-path-nosystem'] = Ms { $env:GIT_CONFIG_NOSYSTEM = '1'; & $onPath -C $repo status --porcelain > $null; Remove-Item Env:GIT_CONFIG_NOSYSTEM }
$settings = @('-c', 'core.fscache=true', '-c', 'core.preloadindex=true', '-c', 'core.fsmonitor=false', '-c', 'gc.auto=0', '-c', 'credential.helper=')
$results['status-path-nosystem-settings'] = Ms { $env:GIT_CONFIG_NOSYSTEM = '1'; & $onPath @settings -C $repo status --porcelain > $null; Remove-Item Env:GIT_CONFIG_NOSYSTEM }
"SPEED-MICRO $Label`: " + (($results.GetEnumerator() | ForEach-Object { "$($_.Key) $($_.Value) ms" }) -join '; ')
"git config --system --list:"
& $onPath config --system --list
$global:LASTEXITCODE = 0
