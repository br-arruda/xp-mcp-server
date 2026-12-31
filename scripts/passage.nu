# Takes a repository of records of model 5 to model 6: a new folder, with one folder for each organization, which who
# runs it makes a repository of git. It changes nothing in the records that it reads. `check-passage.nu` says whether
# anything was lost.

const holder = '(?:it\d{2,}|backlog)/'
const held = '^([^/]+/projects/[^/]+)/' + $holder
const code = '^((?:[ \t>]|[-*+][ \t]|\d+[.)][ \t])*(`{3,}|~{3,})[^\n]*\n(?s:.*?)(?:^[ \t>]*\2[`~]*[ \t\r]*$|\z))|(?<!`)(`+)(?!`)(?:(?!\n[ \t]*\n)(?s:.))+?(?<!`)\3(?!`)'
const target = '(?:<([^>\n]*)>|((?:[^\s()<>]|\([^\s()]*\))+))'
const link = '(\]\([ \t]*|^ {0,3}\[(?!\^)[^\]\n]+\]:[ \t]*)' + $target + '|(\b(?:href|src)=")([^"\n]*)'

def main [
  old: path # the repository of the records of model 5
  new: path # the folder to make, which must not exist
] {
  # The folder of work changes below, and these may be relative to it.
  let old = $old | path expand --no-symlink
  let new = $new | path expand --no-symlink
  if ($new | path exists) { error make --unspanned {msg: $"($new) exists, and the records go to a new folder"} }
  if (open --raw ($old | path join xp-model) | lines | first) != '5' {
    error make --unspanned {msg: $"The records in ($old) are not of model 5"}
  }
  cd $old
  let files = glob **/* --no-dir --relative-paths --exclude [.git/**] | each { path split | str join '/' } | sort
  let projects = $files | parse --regex '^(?<folder>(?<organization>[^/]+)/[^/]+/(?<label>[^/]+))/project\.md$'
  let at_root = $files | where { is-at-root }
  let of_projects = $files | where { not ($in | is-at-root) }
  let units = $of_projects | each {|file| $file | split row '/' | first (if $file =~ ('^([^/]+/){3}' + $holder) { 5 } else { 4 }) | str join '/' } | uniq
    | each {|from| {from: $from, to: ($from | place)} }

  refuse 'These files are in no project' ($of_projects | where ($it | path split | take 3 | str join '/') not-in $projects.folder)
  refuse 'These projects have one label in one organization' (repeated $projects {|it| $"($it.organization)/($it.label)" } | get --optional folder)
  refuse 'These would go to one place' (repeated $units {|it| $it.to } | get --optional from)

  let repositories = $projects | insert repository {|it| settings $"($it.folder)/project.md" | get --optional repository }
  let texts = $of_projects | where $it ends-with .md | par-each {|from|
    let before = open --raw $from | collect
    # A file with bytes that are no text is of the code of a spike, and has no link to follow.
    if ($before | describe) != binary {
      let to = $from | place
      let after = match $to {
        $it if $it =~ '^[^/]+/projects/[^/]+/project\.md$' => ($before | without-repository $from)
        $it if $it =~ '^[^/]+/projects/[^/]+/(iterations/\d+|(stories|bugs)/[SB]\d+|spikes/K\d+/README)\.md$' => {
          $before | with-heading $from ($repositories | where {|it| $from starts-with $"($it.folder)/" } | first | get repository)
        }
        _ => {top: '', below: $before}
      }
      let text = if ($after | is-empty) { null } else { $after.top + ($after.below | links ($from | path dirname) ($to | path dirname)) }
      if $text != $before { {from: $from, to: $to, text: $text} }
    }
  }
  refuse 'These have no fields or no title that can be read' ($texts | where text == null | get --optional from)

  for organization in ($projects.organization | uniq) {
    for file in $at_root { copy $file ($new | path join $organization $file) }
    "6\n" | save --force ($new | path join $organization xp-model)
  }
  for unit in $units { copy $unit.from ($new | path join $unit.to) }
  for it in $texts { $it.text | save --force --raw ($new | path join $it.to) }
  print $"($projects | length) projects are in ($new): run check-passage.nu before they are used"
}

def refuse [why: string, which: any] {
  if ($which | is-not-empty) {
    # An error of nushell would break the names between two lines.
    print --stderr $"($why):" ...($which | sort)
    exit 1
  }
}

def repeated [among: table, by: closure] {
  $among | group-by $by | values | where ($it | length) > 1 | flatten
}

def copy [from: string, to: path] {
  mkdir ($to | path dirname)
  cp --recursive $from $to
}

def is-at-root []: string -> bool { $in =~ '^\.|^[^/]+$' }

# Where what is at this place of model 5 is in model 6, from the folder that has the organizations.
def place []: string -> string {
  $in
  | str replace --regex '^([^/]+)/[^/]+/([^/]+)' '${1}/projects/${2}'
  | str replace --regex ($held + '(S\d{3,}\.md)$') '${1}/stories/${2}'
  | str replace --regex ($held + '(B\d{3,}\.md)$') '${1}/bugs/${2}'
  | str replace --regex ($held + '(K\d{3,})(?=/|$)') '${1}/spikes/${2}'
  | str replace --regex '^([^/]+/projects/[^/]+)/it(\d{2,})/iteration\.md$' '${1}/iterations/${2}.md'
}

def parts []: string -> any {
  parse --regex '(?s)\A(?<open>---[ \t\r]*\n)(?<fields>.*?\n)(?<close>---[ \t\r]*(?:\n|\z))(?<below>.*)\z' | get --optional 0
}

def settings [file: string] {
  try { open --raw $file | parts | get fields | from yaml } catch { refuse 'The settings cannot be read' [$file] }
}

def without-repository [file: string]: string -> record {
  let before = $in | parts
  let set = settings $file
  let has_documents = [project_document decisions contracts] | any {|it| ($set | get --optional storage | get --optional $it | get --optional storage) != local }
  let fields = if $has_documents { $before.fields } else { $before.fields | str replace --regex --multiline '^repository:.*\n' '' }
  {top: ($before.open + $fields + $before.close), below: $before.below}
}

def with-heading [file: string, repository: any]: string -> any {
  let before = $in | parts
  if $before == null { return null }
  # An empty line is of the title when another line of it comes after.
  let cut = $before.fields | parse --regex '(?m)\A(?<above>(?s:.*?))^(?<title>title[ \t]*:.*(?:\n(?:[ \t\r]*\n)*[ \t]+\S.*)*)\n(?<under>(?s:.*))\z' | get --optional 0
  if $cut == null { return null }
  let read = try { $cut.title | from yaml | get title } catch { return null }
  # YAML takes a title such as 1.10 for a number, and would write it as another.
  let title = if ($read | describe) == string { $read } else { $cut.title | str replace --regex '^title[ \t]*:' '' | str trim }
  if ($title | is-empty) { return null }

  let iteration = $file | parse --regex '/it0*(?<number>\d+)/[^/]+(?:/README\.md)?$' | get --optional 0.number
  let added = if $file ends-with /iteration.md { [] } else {
    [(if $iteration != null { $"iteration: ($iteration)" }) (if $repository != null { $"repositories: [($repository)]" })] | compact
  }
  let line_end = if $before.open ends-with "\r\n" { "\r\n" } else { "\n" }
  let fields = $cut.above + ($added | each { $in + $line_end } | str join) + $cut.under
  let heading = $"# ($title | str replace --all "\n" '<br>')($line_end)"
  let gap = if $before.below =~ '\A(\r?\n|\z)' { '' } else { $line_end }
  {top: ($before.open + $fields + $before.close + $heading + $gap), below: $before.below}
}

def links [from: string, to: string]: string -> string {
  $in | str replace --all --multiline --regex ($code + '|' + $link) {|block fence ticks open angled plain attribute quoted|
    let whole = $in
    let led = [$angled $plain $quoted] | compact | get --optional 0
    if $led == null { $whole } else {
      let leads = $led | lead $from $to
      if $leads == $led { $whole } else if $angled != null { $"($open)<($leads)>" } else { $"($open)($attribute)($leads)" }
    }
  }
}

def lead [from: string, to: string]: string -> string {
  let led = $in
  if $led =~ '^([A-Za-z][A-Za-z0-9+.-]*:|[/#?]|$)' { return $led }
  let written = $led | parse --regex '^(?<path>[^#?]*)(?<rest>.*)$' | first
  let path = try { $written.path | str replace --all '+' '%2B' | url decode } catch { return $led }
  let there = $path | from-folder $from
  if $there == null or not ($there | path exists) { return $led }
  let now = if ($there | is-at-root) { $"($to | split row '/' | first)/($there)" } else { $there | place }
  if ($path | from-folder $to) == $now { return $led }
  let here = $to | split row '/'
  let parts = $now | split row '/'
  let common = $here | zip $parts | take while {|it| $it.0 == $it.1 } | length
  let way = [...($here | skip $common | each { '..' }) ...($parts | skip $common)] | str join '/'
  let slash = if $path ends-with '/' { '/' } else { '' }
  # The percent goes first, or it would be taken for what the others become.
  ([[mark written]; ['%' '%25'] [' ' '%20'] ['(' '%28'] [')' '%29'] ['#' '%23'] ['?' '%3F']]
    | reduce --fold $"($way)($slash)" {|it, text| $text | str replace --all $it.mark $it.written }) + $written.rest
}

# Nothing, when the way leaves the records.
def from-folder [folder: string]: string -> any {
  $in | split row '/' | reduce --fold ($folder | split row '/') {|part, at|
    if $at == null or ($part == '..' and ($at | is-empty)) { null
    } else if $part == '..' { $at | drop
    } else if $part in ['' '.'] { $at
    } else { $at | append $part }
  } | if $in == null { null } else { str join '/' }
}
