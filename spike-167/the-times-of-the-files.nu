for entry in (git ls-tree -r -t -z HEAD | split row (char nul) | where $it != '') {
  let parts = $entry | split row --number 2 (char tab)
  let about = $parts.0 | split row ' '
  if $about.1 in [tree blob] {
    let time = 2000-01-01T00:00:00Z + ($about.2 | str substring 0..<7 | into int --radix 16 | into duration --unit sec)
    touch --modified --timestamp $time ($env.GITHUB_WORKSPACE | path join $parts.1)
  }
}
