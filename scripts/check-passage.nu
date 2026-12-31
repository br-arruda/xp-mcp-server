# Compares records of model 5 with what `passage.nu` made of them, file by file, and fails when anything differs but what
# the model changes. It shares nothing with that script, or a mistake there would pass here too.

const target = '(\]\([ \t]*<)([^>\n]*)|(\]\([ \t]*)((?:[^\s()<>]|\([^\s()]*\))+)|(^ {0,3}\[[^\]^\n][^\]\n]*\]:[ \t]*<?)([^\s<>]+)|(\b(?:href|src)=")([^"\n]*)'

def main [
  old: path # the repository of the records of model 5
  new: path # the folder that passage.nu made
] {
  # Split and joined, they have no separator at the end, which would hide that a file is in them.
  let old = $old | path expand --no-symlink | path split | path join
  let new = $new | path expand --no-symlink | path split | path join
  let before = files-of $old .git/**
  let projects = $before | where $it =~ '^[^/.][^/]*/[^/]+/[^/]+/project\.md$' | each {|file| project-in $old $file }
  let expected = $before | each {|file|
    if $file =~ '^\.' or '/' not-in $file {
      $projects.organization | uniq | each {|organization| {from: $file, to: $"($organization)/($file)"} }
    } else { [{from: $file, to: ($file | destination)}] }
  } | flatten
  # A join, because to look for each file in the list of all takes hours in records with a cache beside the code of a spike.
  let both = $expected | join --outer (files-of $new */.git/** | wrap file) to file

  let missing = $both | where file == null | each {|it| $"($it.to): it is missing, and was ($it.from)" }
  let invented = $both | where to == null | each {|it| $"($it.file): it was in no place before" }
  let differ = $both | where to != null and file != null | par-each --keep-order {|it|
    let runs = [($old | path join $it.from) ($new | path join $it.to)] | each { is-executable }
    let said = if $runs.0 == $runs.1 { [] } else { [$"it runs as a program: ($runs.1), and before: ($runs.0)"] }
    let said = $said ++ (try { differences $old $new $it $projects } catch {|failed| [$"it cannot be compared: ($failed.msg)"] })
    $said | each {|what| $"($it.to): ($what)" }
  } | flatten

  let wrong = [...$missing ...$invented ...$differ]
  for line in $wrong { print $line }
  for project in $projects {
    let own = $expected.from | where { $in starts-with $"($project.folder)/" }
    let items = $own | where { ($in | kind) == item } | each {|file| read-fields ($old | path join $file) | get --optional status | default 'no status' }
    let statuses = $items | uniq --count | sort-by value | each {|it| $"($it.count) ($it.value)" } | str join ', '
    print $"($project.organization)/($project.label): ($own | where { ($in | kind) == iteration } | length) iterations, ($items | length) items: ($statuses)"
  }
  if ($wrong | is-not-empty) {
    print $"($wrong | length) differences"
    exit 1
  }
  print $"($expected | length) files are as they were"
}

# Compares what git ignored and had in the old repository with what `git add` staged in the new one, before the commit: a
# rule of the root, of the folder of an iteration or of one repository may not be over the same files any more.
def "main staged" [
  old: path # the repository of the records of model 5
  new: path # the folder of the organization, which is a repository now, and has its name
] {
  let organization = $new | path expand --no-symlink | path basename
  let staged = git-files $new [--cached] | wrap file
  let ignored = git-files $old [--others --ignored --exclude-standard] | placed-in $organization
  let had = git-files $old [--cached] | where { '/' in $in and ($old | path join $in | path exists --no-symlink) } | placed-in $organization

  let shown = $ignored | join $staged file | each {|it| $"($it.file): git ignored it as ($it.from), and it is staged" }
  let lost = $had | join --left ($staged | insert is_staged true) file | where is_staged? == null
    | each {|it| $"($it.file): git had it as ($it.from), and it is not staged" }
  let wrong = [...$shown ...$lost]
  for line in $wrong { print $line }
  if ($wrong | is-not-empty) {
    print $"($wrong | length) differences: do not commit"
    exit 1
  }
  print $"nothing that git ignored is staged, and the ($had | length) files that it had are"
}

def git-files [repository: path, which: list<string>]: nothing -> list<string> {
  let said = ^git -C $repository ls-files -z ...$which | complete
  if $said.exit_code != 0 { error make --unspanned {msg: $"git cannot list the files of ($repository): ($said.stderr)"} }
  # Another repository inside ends in a slash.
  $said.stdout | split row (char --integer 0) | where { is-not-empty } | str trim --right --char '/'
}

# Where each file is from the folder of the organization, without the files of the others.
def placed-in [organization: string]: list<string> -> table {
  $in | each {|from|
    let to = if $from =~ '^\.' or '/' not-in $from { $"($organization)/($from)" } else { $from | destination }
    if $to != null and $to starts-with $"($organization)/" { {from: $from, file: ($to | str substring (($organization | str length) + 1)..)} }
  } | compact
}

# Windows has no such mark, and there it is always false.
def is-executable []: path -> bool { (ls --long --directory $in | get --optional 0.mode | default '') =~ '^..x' }

def files-of [folder: path, except: string] {
  cd $folder
  glob **/* --no-dir --relative-paths --exclude [$except] | each { path split | str join '/' } | sort
}

def project-in [old: path, file: string] {
  let set = read-fields ($old | path join $file)
  let parts = $file | split row '/'
  let places = [project_document decisions contracts] | each {|it| $set | get --optional ([storage $it storage] | each { {value: $in, optional: true} } | into cell-path) }
  {
    organization: $parts.0, label: $parts.2, folder: ($parts | first 3 | str join '/')
    repository: ($set | get --optional repository), is_all_local: ($places == [local local local])
  }
}

def read-fields [file: path] { open --raw $file | collect | apart | get fields | str join "\n" | from yaml }

def kind []: string -> string {
  match ($in | split row '/' | skip 3) {
    [project.md] => 'settings'
    [$holder iteration.md] if $holder =~ '^it\d\d+$' => 'iteration'
    [$holder $name] if $holder =~ '^(it\d\d+|backlog)$' and $name =~ '^[SB]\d{3,}\.md$' => 'item'
    [$holder $name README.md] if $holder =~ '^(it\d\d+|backlog)$' and $name =~ '^K\d{3,}$' => 'item'
    _ => 'other'
  }
}

# Of a folder too; nothing for one that the model no longer has.
def destination []: string -> any {
  let parts = $in | split row '/'
  if ($parts | length) < 3 { return null }
  let inside = $parts | skip 3
  let is_held = $inside.0? != null and $inside.0 =~ '^(it\d\d+|backlog)$'
  let folder = match ($inside.1? | default '' | split chars | get --optional 0) { S => 'stories', B => 'bugs', K => 'spikes', _ => null }
  let way = if not $is_held { $inside
    } else if ($inside | skip 1) == [iteration.md] { [iterations $"($inside.0 | str substring 2..).md"]
    } else if $folder == spikes and $inside.1 =~ '^K\d{3,}$' { [spikes ...($inside | skip 1)]
    } else if $folder != null and ($inside | length) == 2 and $inside.1 =~ '^[SB]\d{3,}\.md$' { [$folder $inside.1]
    } else { $inside }
  [$parts.0 projects $parts.2 ...$way] | str join '/'
}

def differences [old: path, new: path, it: record, projects: table]: nothing -> list<string> {
  let was = $old | path join $it.from
  let is = $new | path join $it.to
  if $it.from == xp-model {
    return (if (open --raw $is | str trim) == '6' { [] } else { ['it does not say model 6'] })
  }
  if $it.from !~ '\.md$' or '/' not-in $it.from {
    return (if (open --raw $was | hash sha256) == (open --raw $is | hash sha256) { [] } else { ['its bytes differ'] })
  }
  let before = open --raw $was | collect
  let after = open --raw $is | collect
  if ($before | describe) == binary or ($after | describe) == binary {
    return (if $before == $after { [] } else { ['its bytes differ'] })
  }
  let kind = $it.from | kind
  if $kind == other { return (compare-text $before $after $old $new $it) }

  let project = $projects | where {|project| $it.from starts-with $"($project.folder)/" } | first
  let before = $before | apart
  let after = $after | apart
  if $kind == settings {
    let kept = $before.fields | where { not ($project.is_all_local and $in starts-with 'repository:') }
    return [
      ...(compare-lines [$before.open ...$kept $before.close] [$after.open ...$after.fields $after.close])
      ...(compare-text $before.below $after.below $old $new $it)
    ]
  }

  let set = $after.fields | str join "\n" | from yaml
  let iteration = if $kind == item { $it.from | parse --regex '/it(?<number>\d+)/' | get --optional 0.number | if $in != null { into int } }
  let repositories = if $kind == item and $project.repository != null { [$project.repository] }
  let added = $after.fields | where $it =~ '^(iteration|repositories):'
  let kept = $after.fields | where $it !~ '^(iteration|repositories):'
  let at = $before.fields | enumerate | where item =~ '^title[ \t]*:' | first | get index
  let below_title = $before.fields | skip ($at + 1) | take until {|line| $line =~ '^\S' } | reverse | skip while {|line| ($line | str trim) == '' }
  let gone = 1 + ($below_title | length)
  let rest = [...($before.fields | first $at) ...($before.fields | skip ($at + $gone))]
  let title = read-fields $was | get title
  let text = if ($title | describe) == string { $title } else { $before.fields | get $at | split row --number 2 ':' | last | str trim }
  let cr = if $before.open ends-with "\r" { "\r" } else { '' }
  let heading = $"# ($text | split row "\n" | str join '<br>')($cr)"
  let below = $after.below | split row --number 2 "\n"
  let gap = if $before.below == '' or $before.below =~ '\A\r?\n' { '' } else { $"($cr)\n" }
  let under = $below.1? | default ''
  [
    (if ($set | get --optional iteration) != $iteration { $"its iteration is ($set | get --optional iteration), and was ($iteration)" })
    (if ($set | get --optional repositories) != $repositories { $"its repositories are ($set | get --optional repositories | to nuon), and the one of its project is ($project.repository)" })
    (if ($added | any {|line| ($line ends-with "\r") != ($cr != '') }) { 'the lines of its new fields do not end as the others' })
    (if $below.0 != $heading { $"its title is ($below.0 | to nuon), and was ($heading | to nuon)" })
    (if not ($under starts-with $gap) { 'no empty line, with the line end of the file, is below its title' })
    ...(compare-lines [$before.open ...$rest $before.close] [$after.open ...$kept $after.close])
    ...(compare-text $before.below ($under | str substring ($gap | str length)..) $old $new $it)
  ] | compact
}

def apart []: string -> record {
  let lines = $in | split row "\n"
  let marks = $lines | enumerate | where { ($in.item | str trim --right) == '---' } | get index
  if $marks.0? != 0 or $marks.1? == null { error make {msg: 'it has no fields'} }
  {open: $lines.0, close: ($lines | get $marks.1), fields: ($lines | first $marks.1 | skip 1), below: ($lines | skip ($marks.1 + 1) | str join "\n")}
}

def compare-lines [before: list<string>, after: list<string>]: nothing -> list<string> {
  if $before == $after { return [] }
  let lost = $before | where $it not-in $after
  let added = $after | where $it not-in $before
  [$"its fields differ: ($lost | to nuon) became ($added | to nuon)"]
}

def compare-text [before: string, after: string, old: path, new: path, it: record]: nothing -> list<string> {
  let was = $before | without-targets | split row "\n"
  let is = $after | without-targets | split row "\n"
  if $was != $is {
    let at = $was | zip $is | take while {|pair| $pair.0 == $pair.1 } | length
    return [$"its text differs: ($was | get --optional $at | to nuon) became ($is | get --optional $at | to nuon)"]
  }
  let changed = $before | targets | zip ($after | targets) | where {|pair| $pair.0 != $pair.1 }
  # In code there is no link, so there only what changed has to be right.
  let links = if $before =~ '[`~]' { $before | without-code | targets | zip ($after | without-code | targets) } else { $before | targets | zip ($after | targets) }
  [...$changed ...$links] | uniq | each {|pair| astray $pair.0 $pair.1 $old $new $it } | compact
}

def targets []: string -> list<string> {
  $in | parse --regex ('(?m)' + $target) | each {|it| [$it.capture1 $it.capture3 $it.capture5 $it.capture7] | where { is-not-empty } | get --optional 0 | default '' }
}

def without-targets []: string -> string {
  $in | str replace --all --multiline --regex $target {|a _a b _b c _c d _d| $"([$a $b $c $d] | compact | first)\u{0}" }
}

def without-code []: string -> string {
  mut fence = ''
  mut kept = []
  for line in ($in | split row "\n") {
    let bare = $line | str replace --regex '^(?:[ \t>]|[-*+][ \t]|\d+[.)][ \t])*' '' | str trim --right
    if $fence != '' {
      if ($bare starts-with $fence) and ($bare | str trim --char ($fence | str substring 0..0)) == '' { $fence = '' }
    } else if $bare =~ '^(`{3,}[^`]*|~{3,}.*)$' {
      $fence = $bare | parse --regex '^(?<marks>`+|~+)' | get 0.marks
    } else { $kept = $kept | append $line }
  }
  $kept | str join "\n" | split row --regex '\n[ \t]*\n' | str replace --all --regex '(?s)(?<!`)(`+)(?!`).+?(?<!`)\1(?!`)' '' | str join "\n\n"
}

def astray [was: string, is: string, old: path, new: path, it: record] {
  let led = $was | leads-to ($old | path join $it.from)
  if $led == null or not ($led starts-with $"($old)(char path_sep)") or not ($led | path exists) {
    return (if $was != $is { $"the link ($was) led to nothing among the records, and became ($is)" })
  }
  let place = $led | path relative-to $old | path split | str join '/'
  let wanted = if $place =~ '^\.' or '/' not-in $place { $"($it.to | split row '/' | first)/($place)" } else { $place | destination }
  let leads = $is | leads-to ($new | path join $it.to)
  if $wanted == null or $leads != ($new | path join ...($wanted | split row '/')) or not ($leads | path exists) {
    $"the link ($was) led to ($place), and ($is) does not"
  } else if ($was | str replace --regex '^[^#?]*' '') != ($is | str replace --regex '^[^#?]*' '') {
    $"the link ($was) became ($is), which is of another part of the file"
  }
}

# The full path, or nothing for a link that is of no file.
def leads-to [file: path]: string -> any {
  if $in =~ '^([A-Za-z][A-Za-z0-9+.-]*:|/)' { return null }
  let way = $in | split row --regex '[#?]' | first
  if $way == '' { return null }
  try { $file | path dirname | path join ...($way | str replace --all '+' '%2B' | url decode | split row '/' | where $it != '') | path expand --no-symlink } catch { null }
}
