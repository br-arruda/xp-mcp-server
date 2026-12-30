# What the notes of a release say before its lists: what each pull request that it brings changes for who uses xp, and
# the vulnerabilities of xp that it corrects. It runs in a clone that has the tags.

const title_of_changes = '## What changes for who uses xp'
const lists = '## Changelog'

# GitHub refuses notes of over 125,000 characters. The rest is for the lists, of which the longest had 26,000.
const most = 60_000

# What a text may have, and nothing else, because in the page of the notes it could hide what comes below it or pass for
# another part of them, and a script does not read markdown in every case as GitHub does. Each line is harmless by itself,
# whatever is around it: no character here opens HTML, a block or a title, and code ends in the line where it starts.
const plain = r#'(?:[\p{L}\p{N} .,;:'"()/%+=*_?!#–—‘’“”…-]|`[^`\p{C}]+`)+'#
const starts_plain = '(?!\d+[.)](?: |$))(?:\*\*)?(?=[\p{L}\p{N}("`])'

def main [] {
  print "Say `release <folder>` or `rewrite [--write] [--replace] [<tag>...]`."
  exit 1
}

# Writes it in the notes of each release in the folder where the job `build` of the CI leaves them.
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
        with-mark $summary $notes | save --force $file
      }
    } catch {|failed|
      print $"::warning::The notes of ($tag) are only the lists, because the rest could not be read: ($failed.msg | lines | first)"
    }
  }
}

# Shows the notes that the releases already published would have, all of them when no tag is given, and with `--write`
# puts them on GitHub. A release with nothing to say before its lists stays as it is, and so does one where a person wrote
# above them, but with `--replace`.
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
  if not $parts.own and not $replace {
    error make {msg: "a person wrote above its lists, or changed what the script wrote there. See it, and give --replace to lose it"}
  }
  let notes = with-mark $summary $parts.kept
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
  let corrected = vulnerabilities ($tag | str replace --regex '^v' '') | fitting $tag $most
  let changes = $changes | fitting $tag ($most - ($corrected | each { str length } | append 0 | math sum))
  [
    ...(if ($changes | is-not-empty) { [$title_of_changes ...$changes] } else { [] })
    ...(if ($corrected | is-not-empty) {
      ['## Security' 'This version corrects these vulnerabilities of xp:' ($corrected | str join "\n")]
    } else { [] })
  ] | str join "\n\n"
}

# The texts that fit in the room, with a warning for each of the others.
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

# The mark, which GitHub does not show, tells a later run what the script wrote from what a person did.
def with-mark [summary: string, kept: string]: nothing -> string {
  $"($summary)\n\n<!-- Made by scripts/notes.nu: ($summary | hash sha256) -->\n\n($kept)"
}

# What published notes have above their lists, whether it can be replaced, and the rest. The text of a pull request may
# have a sample with the same lines, so the last one counts.
def apart []: string -> record<own: bool, kept: string> {
  let lines = $in | split row "\n" | enumerate
  let marks = $lines | where item =~ '^<!-- Made by scripts/notes\.nu: [0-9a-f]{64} -->$'
  let starts = $lines | where ($it.item | str trim) == $lists
  let lines = $lines | get item
  if ($marks | is-not-empty) {
    let mark = $marks | last
    let above = $lines | take $mark.index | str join "\n" | str trim
    {own: ($mark.item =~ ($above | hash sha256)), kept: ($lines | skip ($mark.index + 1) | skip while {|line| ($line | str trim) == '' } | str join "\n")}
  } else if ($starts | is-not-empty) {
    let start = $starts | last | get index
    {own: (($lines | take $start | str join | str trim) == ''), kept: ($lines | skip $start | str join "\n")}
  } else {
    {own: true, kept: ($lines | str join "\n")}
  }
}

# Each pull request enters `master` by one commit, and `--first-parent` passes over the ones of its branch.
def pull-requests [previous: string, commit: string] {
  let range = if $previous == '' { $commit } else { $"($previous)..($commit)" }
  let commits = git log --first-parent --reverse --format=%H $range
  $commits | lines | each {|commit|
    let said = gh api $"repos/{owner}/{repo}/commits/($commit)/pulls"
    $said | from json --strict | where merge_commit_sha == $commit and merged_at != null
  } | flatten
}

# What the section of that name says, without the comments of the template, or the first line of it that is not plain
# text. The description may have changed after the merge, with no review.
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
