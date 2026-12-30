# What the notes of a release say before its lists: what each pull request that it brings changes for who uses xp, and
# the vulnerabilities of xp that it corrects. It runs in a clone that has the tags.

const title_of_changes = '## What changes for who uses xp'
const lists = '## Changelog'

# GitHub refuses notes of over 125,000 characters. The rest is for the lists, of which the longest had 26,000.
const most = 60_000

# What markdown reads before the text of a line: spaces, a quote, and the mark of an item of a list.
const inside_of = '(?:[ \t>]|[-*+](?=[ \t])|\d{1,9}[.)](?=[ \t]))*'
const code = '((?<!`)(`+)(?!`).*?(?<!`)\2(?!`))'
const html = '<[A-Za-z/!?]'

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
    let title = $pull.title | str replace --regex '^\w+(\([^)]*\))?!?: ' ''
    if $section.text != '' {
      {name: $"#($pull.number)", text: $"### ($title) \([#($pull.number)]\(($pull.html_url)))\n\n($section.text)"}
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
    {own: ($mark.item =~ ($above | hash sha256)), kept: ($lines | skip ($mark.index + 2) | str join "\n")}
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

# What the section of that name says, without the comments of the template, or why it cannot be copied. The description may
# have changed after the merge, with no review, and in one page of markdown it could hide what comes below it or pass for
# another part of the notes. So what is not surely closed is left out, and its headings go below the ones of the notes.
def section []: string -> record<text: string, why: string> {
  let lines = $in | str replace --all --regex '\r\n?' "\n" | split row "\n"
  if ($lines | all {|line| ($line | str trim) != $title_of_changes }) { return {text: '', why: ''} }
  mut kept = []
  mut inside = false
  mut mark = ''
  mut outer = ''
  mut comment = false
  mut unpaired = false
  mut code_with_html = false
  mut before = ''
  for given in $lines {
    if $mark != '' {
      let blank = ($given | str trim --right) == ($outer | str trim --right)
      if not $blank and ($given | str trim) != '' and not ($given | str starts-with $outer) {
        return (left-out "a block of code goes on outside the list or the quote where it starts")
      }
      let end = $given | str replace $outer '' | parse --regex '^(?<spaces> {0,3})(?<mark>`{3,}|~{3,})[ \t]*$'
      if ($end | is-not-empty) and ($end.0.mark | str starts-with $mark) {
        if $outer != '' and $end.0.spaces != '' {
          return (left-out "a block of code does not end in the column where it starts")
        }
        $mark = ''
      }
      if $inside { $kept ++= [$given] }
      continue
    }
    mut line = $given
    if $comment {
      let end = $line | str index-of '-->'
      if $end < 0 { continue }
      $line = $line | str substring ($end + 3)..
      $comment = false
    }
    $line = $line | str replace --all --regex ($code + '|<!--.*?-->') '$1'
    if ($line | str replace --all --regex $code '') =~ '<!--' {
      $comment = true
      $line = $line | str replace --regex ('^((?:' + $code + '|(?!<!--).)*)<!--.*$') '$1'
    }
    let block_starts = $line | parse --regex ('^(?<outer>' + $inside_of + ')(?<mark>`{3,}(?=[^`]*$)|~{3,})')
    if ($block_starts | is-not-empty) {
      $mark = $block_starts.0.mark
      $outer = $block_starts.0.outer | str replace --all --regex '[^ \t>]' ' '
      if $inside { $kept ++= [$line] }
      $before = ''
      continue
    }
    let heading = $line | parse --regex ('^(?<outer>' + $inside_of + ')(?<level>#{1,6})(?<rest>(?:[ \t].*)?)$')
    if ($heading | is-not-empty) {
      let heading = $heading.0
      let level = $heading.level | str length
      if $level <= 2 and $heading.outer =~ '^ {0,3}$' {
        if $inside { break }
        $inside = ($line | str trim) == $title_of_changes
        continue
      }
      $line = $heading.outer + ('' | fill --character '#' --width ([6 ([4 ($level + 1)] | math max)] | math min)) + $heading.rest
      # Farther in, it may be the text of a paragraph, which a line of dashes makes a title.
      $before = if $heading.outer =~ '^ {0,3}$' { '' } else { $line }
    } else {
      if $inside and ($before | str trim) != '' and $line =~ ('^' + $inside_of + '(=+|-+)[ \t]*$') {
        return (left-out "a line of dashes or of equals makes a title of the text above it")
      }
      $before = $line
    }
    if $inside {
      let text = $line | str replace --all --regex '<https?://[^\s<>]*>' ''
      let without_code = $text | str replace --all --regex $code ''
      if $without_code =~ $html { return (left-out "it has HTML") }
      if $text =~ $html { $code_with_html = true }
      if $without_code =~ '`' or $text =~ '\\`' { $unpaired = true }
      $kept ++= [$line]
    }
  }
  if $mark != '' { return (left-out "a block of code has no end") }
  if $comment { return (left-out "a comment has no end") }
  if $unpaired and $code_with_html { return (left-out "it may have HTML, because a mark of code has no pair") }
  {text: ($kept | skip while {|line| ($line | str trim) == '' } | str join "\n" | str trim --right), why: ''}
}

def left-out [why: string]: nothing -> record<text: string, why: string> { {text: '', why: $why} }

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
    {name: $name, text: $"- [($name)]\(($advisory.html_url)): ($advisory.summary)"}
  }
}
