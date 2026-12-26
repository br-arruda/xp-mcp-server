let processes = $env.PROCESSES | split row ' '
let tests = open --raw tests.json
  | lines
  | each {|line| try { $line | from json --strict } }
  | where {|entry| $entry.Test? != null }
  | group-by --to-table {|entry| $"($entry.Package) ($entry.Test)" }
  | each {|test|
      let ends = $test.items.Action | where $it in [run pass fail skip]
      {
        name: $test.closure_0
        ended: (if ($ends | is-empty) { null } else { $ends | last })
        said: ($test.items | where Action == output | get Output | str join)
      }
    }
  | sort-by name
for test in ($tests | where ended in [run fail]) {
  print $"::group::($test.name) (if $test.ended == run { 'never ended' } else { 'failed' })"
  print $test.said
  print "::endgroup::"
}
let skipped = $tests | where ended == skip | where ($it.name | split row ' ' | get 1) not-in $processes | each {|test|
  # The reason is what the test said last: the line of its skip, and not anything it logged before.
  let why = $test.said | lines | str trim | where $it != '' and $it !~ '^(=== |--- )' | prepend '' | last
  {name: $test.name, why: $why}
}
for test in $skipped { print $"($test.name), skipped: ($test.why)" }
$skipped | each {|test| $"($test.name)\t($test.why)\n" } | str join | save --force skipped.txt
print $"($skipped | length) tests skipped."
