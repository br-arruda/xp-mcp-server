const title_of_changes = '## What changes for who uses xp'
const lists = '## Changelog'

# GitHub refuses notes of over 125,000 characters.
const most = 125_000
const most_before_lists = 60_000
# The job `release` adds the list of pull requests of GitHub after this script, which may not ask for it.
const for_pull_requests = 30_000

# Anything else could hide what comes below it in the page of the notes, or pass for another part of them, and a script does
# not read markdown in every case as GitHub does. So each line is harmless by itself: no character here opens HTML, a block
# or a title, and code ends in the line where it starts.
const plain = r#'(?:[\p{L}\p{N} .,;:'"()/%+=*_?!#–—‘’“”…-]|`[^`\p{C}]+`)+'#
const starts_plain = '(?!\d+[.)](?: |$))(?:\*\*)?(?=[\p{L}\p{N}("`])'

def main [] {
  print "Say `release <folder>` or `rewrite [--write] [--replace] [<tag>...]`."
  exit 1
}

# Write, in the notes of each release in the folder, what goes before the lists.
def "main release" [folder: path] {
  for release in (ls $folder | where type == dir | get name) {
    let tag = $release | path basename
    let file = $release | path join changelog.md
    let before = $release | path join previous-tag
    try {
      let previous = if ($before | path exists) { open --raw $before | str trim } else { '' }
      let summary = summary $tag $previous (open --raw ($release | path join commit) | str trim)
      if $summary != '' {
        let notes = open --raw $file
        with-mark $summary $notes ($most - $for_pull_requests) | save --force $file
      }
    } catch {|failed|
      print $"::warning::The notes of ($tag) are only the lists, because of this: ($failed.msg | lines | first)"
    }
  }
}

# Show the notes of published releases again, or with --write put them on GitHub.
def "main rewrite" [--write, --replace, ...tags: string] {
  let all = if ($tags | is-empty) {
    let said = gh api --paginate --slurp 'repos/{owner}/{repo}/releases?per_page=100'
    $said | from json --strict | flatten | where not draft | get tag_name
  } else { $tags }
  let failed = $all | where {|tag|
    try {
      rewrite-one $tag $write $replace
      false
    } catch {|failure|
      print $"($tag): stays as it is, because of this: ($failure.msg | lines | first)"
      true
    }
  }
  if ($failed | is-not-empty) {
    print $"Not rewritten: ($failed | str join ', ')"
    exit 1
  }
}

def rewrite-one [tag: string, write: bool, replace: bool] {
  let before = git describe --tags --abbrev=0 $"($tag)^" | complete
  let summary = summary $tag ($before.stdout | str trim) $tag
  if $summary == '' {
    print $"($tag): nothing to say before its lists."
    return
  }
  let said = gh api $"repos/{owner}/{repo}/releases/tags/($tag)"
  let published = $said | from json --strict | get body | default '' | str replace --all "\r\n" "\n"
  let parts = $published | apart
  if not $parts.certain {
    error make {msg: $"more than one line may be where its lists start. Take the sample of `($lists)` or of the mark of the script out of it by hand"}
  }
  if not $parts.own and not $replace {
    error make {msg: "a person wrote above its lists, or changed what the script wrote there. See it, and give --replace to lose it"}
  }
  let notes = with-mark $summary $parts.kept $most
  if ($notes | str trim) == ($published | str trim) {
    print $"($tag): already as it would be."
  } else if $write {
    $notes | gh release edit $tag --notes-file -
    print $"($tag): written again."
  } else {
    print $"($tag) would have these notes:\n\n($notes)"
  }
}

def summary [tag: string, previous: string, commit: string] {
  let changes = pull-requests $previous $commit | each {|pull|
    let section = $pull.body | default '' | section
    if $section.why != '' {
      print $"::warning::The notes of ($tag) leave out what #($pull.number) changes: ($section.why)"
    }
    let link = $"[#($pull.number)]\(($pull.html_url))"
    let title = $pull.title | str replace --regex '^\w+(\([^)]*\))?!?: ' ''
    let title = if $title =~ ('^' + $plain + '$') { $"($title) \(($link))" } else { $link }
    if $section.text != '' {
      {name: $"#($pull.number)", text: $"### ($title)\n\n($section.text)"}
    }
  } | compact
  let corrected = vulnerabilities ($tag | str replace --regex '^v' '') | fitting $tag $most_before_lists
  let changes = $changes | fitting $tag ($most_before_lists - ($corrected | each { str length } | append 0 | math sum))
  [
    ...(if ($changes | is-not-empty) { [$title_of_changes ...$changes] } else { [] })
    ...(if ($corrected | is-not-empty) {
      ['## Security' 'This version corrects these vulnerabilities of xp:' ($corrected | str join "\n")]
    } else { [] })
  ] | str join "\n\n"
}

def fitting [tag: string, room: int]: list<any> -> list<string> {
  mut left = $room
  mut kept = []
  for one in $in {
    let length = $one.text | str length
    if $length > $left {
      print $"::warning::The notes of ($tag) leave out ($one.name), which does not fit"
    } else {
      $left -= $length
      $kept ++= [$one.text]
    }
  }
  $kept
}

# GitHub does not show the mark, and only by it a later run tells what the script wrote from what a person did.
def with-mark [summary: string, kept: string, room: int]: nothing -> string {
  let summary = $summary | str trim
  let notes = $"($summary)\n\n<!-- Made by scripts/notes.nu: ($summary | hash sha256) -->\n\n($kept)"
  let length = $notes | str length
  if $length > $room {
    error make {msg: $"with what goes before the lists they would have ($length) characters, and only ($room) fit"}
  }
  $notes
}

# A person may write in the notes a sample with the same lines, and what is cut in the wrong one of them loses the lists.
def apart []: string -> record<own: bool, certain: bool, kept: string> {
  let lines = $in | split row "\n" | enumerate
  let above = {|index| $lines | take $index | get item | str join "\n" | str trim }
  let marks = $lines | where item =~ '^<!-- Made by scripts/notes\.nu: [0-9a-f]{64} -->$'
    | each {|mark| {from: ($mark.index + 1), own: ($mark.item =~ (do $above $mark.index | hash sha256))} }
  let titles = $lines | where ($it.item | str trim) == $lists
    | each {|title| {from: $title.index, own: ((do $above $title.index) == '')} }
  let places = if ($marks | is-empty) { $titles } else { [...$marks ...($titles | where from < ($marks | last).from)] }
  let own = $places | where own
  let place = [...$own ...$places {from: 0, own: true}] | first
  {
    own: $place.own
    certain: ($place.own or ($places | length) == 1)
    kept: ($lines | get item | skip $place.from | skip while {|line| ($line | str trim) == '' } | str join "\n")
  }
}

# Each pull request enters `master` by one commit, and without `--first-parent` the ones of its branch would come too.
def pull-requests [previous: string, commit: string] {
  let range = if $previous == '' { $commit } else { $"($previous)..($commit)" }
  let commits = git log --first-parent --reverse --format=%H $range
  $commits | lines | each {|commit|
    let said = gh api $"repos/{owner}/{repo}/commits/($commit)/pulls"
    $said | from json --strict | where merge_commit_sha == $commit and merged_at != null
  } | flatten
}

# The description may have changed after the merge, with no review, so one line that is not plain leaves all of it out.
def section []: string -> record<text: string, why: string> {
  let lines = $in | str replace --all "\r\n" "\n" | split row "\n" | skip until {|line| ($line | str trim --right) == $title_of_changes }
  let lines = $lines | skip 1 | take until {|line| $line =~ '^##? ' } | enumerate
    | where item !~ '^<!--[^<>]*--> *$'
  let refused = $lines | where item !~ ('^(?: *|(?:- |  - |  )?' + $starts_plain + $plain + ')$')
  if ($refused | is-not-empty) {
    return {text: '', why: $"the line ($refused.0.index + 1) of the section is not plain text, an item of a list or code inside a line"}
  }
  {text: ($lines | get item | str join "\n" | str trim), why: ''}
}

# Who runs this may also see the advisories that are not published yet, and nothing of them may be said.
def vulnerabilities [version: string] {
  let said = gh api --paginate --slurp 'repos/{owner}/{repo}/security-advisories?state=published&per_page=100'
  $said | from json --strict | flatten | where {|advisory|
    $advisory.state == published and ($advisory.vulnerabilities | any {|one|
      # A person writes the versions, with or without the `v` or a `>=`, and may give one for each line of releases.
      $version in ($one.patched_versions | default '' | split row --regex '[\s,]+' | str replace --regex '^(>?=)?v?' '')
    })
  } | each {|advisory|
    let name = $advisory.identifiers | get value | str join ', '
    let summary = if $advisory.summary =~ ('^' + $plain + '$') { $": ($advisory.summary)" } else { '' }
    {name: $name, text: $"- [($name)]\(($advisory.html_url))($summary)"}
  }
}
