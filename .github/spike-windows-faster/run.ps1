# Spike: runs parts of the Windows job of ci.yml, side by side when there are several, as ci.yml runs one, and prints
# one line `SPEED ...` for each. The packages, `-run` and `-skip` are those of ci.yml.
param([string[]] $Parts, [string] $Label, [string] $Round = '1')
$ErrorActionPreference = 'Continue'
$all = @{
  'cmd-1' = @{ packages = @('./cmd/xp/'); run = '^TestA'; skip = @(
      'TestABinaryBuiltWithTheLinkerFlagsGoReleaserSetsSaysThatReleaseAndItsServerAndItsSkillSayTheSame',
      'TestABinaryBuiltWithoutLinkerFlagsSaysItIsADevelopmentBuildOfThisCommitAndItsServerAndItsSkillSayTheSame',
      'TestAServerStartedFromThePathThroughALinkThatWasPointedToAnotherReleaseSaysToRestart',
      'TestAServerWhoseBinaryWasReplacedByAnotherReleaseSaysInEachAnswerAndRefusalToRestart',
      'TestAStartThatAnotherHostAlreadyMadeIsNoSuccessAtTheCommandLine',
      'TestAfterAnUpdateTheServerOnlySaysThatTheSkillIsOfAnotherVersionAndTheNextCommandInstallsItAgain',
      'TestAPersonWhoseTextAnAssistantChangedWhileTheEditorWasOpenIsRefusedAndKeepsWhatWasTyped',
      'TestAHostOfAnotherMachineReachesNoTerminalAsACommandInAMessage',
      'TestAScriptIsExecutableInTheCopyAndAfterItIsWritten',
      'TestANumberThatAnInterruptedCommandChangedIsRefusedOnceWithTheNewOne') }
  'gitstore-3' = @{ packages = @('./internal/gitstore/'); run = '^TestAR'; skip = @() }
  'core-5' = @{ packages = @('./internal/core/'); run = '^TestT'; skip = @('TestTheCodeOfASpikeIsAsExecutableAsThePersonSavedIt') }
}
$work = (Get-Location).Path
$Parts | ForEach-Object -ThrottleLimit 8 -Parallel {
  $part = $_
  $p = ($using:all)[$part]
  $goArgs = @('test', '-json', '-timeout', '30m', '-coverprofile', "cover-$part.out", '-run', $p.run)
  if ($p.skip.Count -gt 0) { $goArgs += @('-skip', "^($($p.skip -join '|'))$") }
  $goArgs += $p.packages
  Set-Location $using:work
  $out = Join-Path $using:work "go-test-$part-$($using:Round).json"
  $watch = [Diagnostics.Stopwatch]::StartNew()
  & go @goArgs > $out
  $code = $LASTEXITCODE
  $watch.Stop()
  $events = Get-Content $out | ForEach-Object { try { $_ | ConvertFrom-Json } catch { } }
  $package = $events | Where-Object { -not $_.Test -and ($_.Action -eq 'pass' -or $_.Action -eq 'fail') } | Select-Object -Last 1
  $cached = @($events | Where-Object { -not $_.Test -and $_.Action -eq 'output' -and $_.Output -match '\(cached\)' }).Count
  $tests = $events | Where-Object { $_.Test -and $_.Test -notmatch '/' -and $_.Action -in 'pass', 'fail', 'skip' }
  $count = @{}
  foreach ($action in 'pass', 'fail', 'skip') { $count[$action] = @($tests | Where-Object Action -eq $action).Count }
  $result = if ($code -eq 0) { 'ok' } else { "FAIL (exit $code)" }
  "Slowest tests of ${part}:"
  $tests | Sort-Object Elapsed -Descending | Select-Object -First 5 | ForEach-Object { "  $($_.Elapsed) s $($_.Test)" }
  $tests | Where-Object Action -eq 'fail' | ForEach-Object { "  failed: $($_.Test)" }
  "SPEED $($using:Label) $part $($using:Round): go test $([math]::Round($watch.Elapsed.TotalSeconds, 1)) s (tests alone $($package.Elapsed) s), $result, $($count.pass) passed, $($count.fail) failed, $($count.skip) skipped, cached $cached, beside $(@($using:Parts).Count - 1)"
}
$global:LASTEXITCODE = 0
