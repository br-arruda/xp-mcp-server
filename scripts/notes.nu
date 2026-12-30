# What the notes of a release say before its lists: what each pull request that it brings changes for who uses xp, and
# the vulnerabilities of xp that it corrects. It runs in a clone that has the tags.

const title_of_changes = '## What changes for who uses xp'
const lists = '## Changelog'

def main [] {
  print "Say `release <folder>` or `rewrite [--write] [<tag>...]`."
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
        let notes = open --raw $file | under $summary
        $notes | save --force $file
      }
    } catch {|failed|
      print $"::warning::The notes of ($tag) are only the lists, because the rest could not be read: ($failed.msg | lines | first)"
    }
  }
}

# Shows the notes that the releases already published would have, all of them when no tag is given, and with `--write`
# puts them on GitHub. A release with nothing to say before its lists stays as it is.
def "main rewrite" [--write, ...tags: string] {
  let all = if ($tags | is-empty) {
    let said = gh api --paginate --slurp 'repos/{owner}/{repo}/releases?per_page=100'
    $said | from json --strict | flatten | where not draft | get tag_name
  } else { $tags }
  for tag in $all {
    let before = git describe --tags --abbrev=0 $"($tag)^" | complete
    let summary = summary $tag ($before.stdout | str trim) $tag
    if $summary == '' {
      print $"($tag): nothing to say before its lists."
      continue
    }
    let said = gh api $"repos/{owner}/{repo}/releases/tags/($tag)"
    let published = $said | from json --strict | get body | str replace --all "\r\n" "\n"
    let notes = $published | under $summary
    if ($notes | str trim) == ($published | str trim) {
      print $"($tag): already as it would be."
    } else if $write {
      $notes | gh release edit $tag --notes-file -
      print $"($tag): written again."
    } else {
      print $"($tag) would have these notes:\n\n($notes)"
    }
  }
}

def summary [tag: string, previous: string, commit: string] {
  let changes = pull-requests $previous $commit | each {|pull|
    let text = $pull.body | default '' | section
    let title = $pull.title | str replace --regex '^\w+(\([^)]*\))?!?: ' ''
    if $text != '' { $"### ($title) \([#($pull.number)]\(($pull.html_url)))\n\n($text)" }
  } | compact
  let corrected = vulnerabilities ($tag | str replace --regex '^v' '')
  [
    ...(if ($changes | is-not-empty) { [$title_of_changes ...$changes] } else { [] })
    ...(if ($corrected | is-not-empty) {
      ['## Security' 'This version corrects these vulnerabilities of xp:' ($corrected | str join "\n")]
    } else { [] })
  ] | str join "\n\n"
}

# The notes, with the summary in the place of what they had before their lists. A sample of a record in the text of a pull
# request may have the same heading, so the lists start at the last one.
def under [summary: string]: string -> string {
  let notes = $in | split row "\n"
  let starts = $notes | enumerate | where ($it.item | str trim) == $lists
  let kept = if ($starts | is-empty) { $notes } else { $notes | skip ($starts | last | get index) }
  $"($summary)\n\n($kept | str join "\n")"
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

# What the section of that name says, without the comments of the template.
def section []: string -> string {
  let lines = $in | str replace --all --regex '(?s)<!--.*?-->' '' | lines
  mut kept = []
  mut inside = false
  mut code = false
  for line in $lines {
    if $line =~ '^\s*(```|~~~)' { $code = not $code }
    if not $code and $line =~ '^##? ' {
      if $inside { break }
      $inside = ($line | str trim) == $title_of_changes
    } else if $inside {
      $kept ++= [$line]
    }
  }
  $kept | str join "\n" | str trim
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
    $"- [($advisory.identifiers | get value | str join ', ')]\(($advisory.html_url)): ($advisory.summary)"
  }
}
