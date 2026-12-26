# A licence asks that its text goes with every copy of the binary. A package may have one of its own, beside the one of
# its library, so each folder from the library down to the package is looked at.
def main [out: path] {
  let version = go env GOVERSION
  # Asked apart, because for a library that Go keeps a copy of go list may answer the root of another one.
  let root = go env GOROOT
  let said = (go list -deps -f
    $'{{if .Standard}}{{.Dir}}{{"\t"}}($root){{"\t"}}($version | str replace go go@){{else if not .Module.Main}}{{.Dir}}{{"\t"}}{{.Module.Dir}}{{"\t"}}{{.Module.Path}}@{{.Module.Version}}{{end}}'
    ./cmd/xp)
  let packages = $said | lines | split column "\t" folder root library | insert files {|package|
    let below = $package.folder | path relative-to $package.root | path split
    0..($below | length) | each {|depth|
      ls --all ([$package.root ...($below | first $depth)] | path join) | where type == file | get name
    } | flatten | where ($it | path parse).extension != go
  }
  let bare = $packages | where ($it.files | path basename | find --ignore-case --regex '^((un)?licen[cs]e|copying)' | is-empty)
  if ($bare | is-not-empty) {
    error make {msg: $"No licence found, and a release has to carry the one of each library: ($bare.library | uniq | str join ', ')"}
  }
  for file in ($packages | select library root files | flatten files | uniq) {
    if ($file.files | path basename) =~ '(?i)^((un)?licen[cs]e|copying|notice|copyright|patents|third.?party)' {
      let kept = [$out $file.library ($file.files | path relative-to $file.root)] | path join
      mkdir ($kept | path dirname)
      # Not copied, because the files of the cache of Go are read-only, and Windows deletes no such file.
      open --raw $file.files | save $kept
    }
  }
}
