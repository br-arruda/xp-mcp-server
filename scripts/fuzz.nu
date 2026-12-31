# Runs every fuzz target of the module with inputs that Go makes, one after another, as go test does no other way. They
# share the time, so that a new target makes no pull request wait longer.
# A number of inputs in place of the time is for the test of this script, which has to pass on a slow machine too.
def main [--time: duration = 3min, --inputs: int] {
  let targets = ls **/*_test.go | get name | each {|file|
    open --raw $file | parse --regex '(?m)^func (?<name>Fuzz\w*)\(' | insert folder ([. ($file | path dirname)] | path join)
  } | flatten
  if ($targets | is-empty) {
    error make {msg: "No fuzz target found"}
  }
  let each = if $inputs == null { $"($time / ($targets | length) / 1ms | math round)ms" } else { $"($inputs)x" }
  let failed = $targets | where {|target|
    let kept = $target.folder | path join testdata fuzz $target.name
    let before = inputs $kept
    print $target.name
    # Go takes up to a minute to make each new input smaller, and meanwhile tries no other.
    let passed = try {
      go test -run '^$' -fuzz $"^($target.name)$" -fuzztime $each -fuzzminimizetime 100x $target.folder
      true
    } catch { false }
    for input in (inputs $kept | where $it not-in $before) {
      print $"This input breaks ($target.name). Commit it, with the correction, as ($input):"
      print (open --raw $input)
    }
    not $passed
  }
  if ($failed | is-not-empty) {
    print $"These targets failed: ($failed.name | str join ', ')"
    exit 1
  }
}

def inputs [folder: string] {
  if ($folder | path exists) { ls $folder | get name } else { [] }
}
