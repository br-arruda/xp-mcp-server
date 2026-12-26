def build [out: path, tag: string] {
  # A tag that waited for its release may be behind the commit of this run.
  git checkout --quiet $tag
  goreleaser release --clean --skip=publish
  let folder = $out | path join $tag
  mkdir ($folder | path join assets)
  # The files that its checksums name: a tag from before Windows was released has no zip.
  let checksums = glob dist/*_checksums.txt
  let files = $checksums | each {|file| open --raw $file | lines | parse --regex '^\S+\s+(?<name>.+)$' | get name } | flatten
  mv ...($files | each {|name| $"dist/($name)" }) ...$checksums ($folder | path join assets)
  mv dist/CHANGELOG.md ($folder | path join changelog.md)
  git rev-parse HEAD | save ($folder | path join commit)
  let before = git describe --tags --abbrev=0 $"($tag)^" | complete
  if $before.exit_code == 0 { $before.stdout | save ($folder | path join previous-tag) }
}

let out = $env.RUNNER_TEMP | path join release
mut tags = []
let current = svu current | str trim
let next = svu next | str trim
# svu answers v0.0.0 before the first tag.
if (git tag --list $current | str trim | is-not-empty) {
  # The list, because asking for one release fails the same way when it is missing and when GitHub is in error.
  let released = gh api --paginate --slurp $"repos/($env.GITHUB_REPOSITORY)/releases"
    | from json | flatten | where tag_name == $current and not draft
  if ($released | is-empty) {
    print $"($current) has a tag and no release: building it."
    build $out $current
    $tags ++= [$current]
  }
}
if $next == $current {
  print $"No feat or fix commit since ($current): no new version."
} else {
  # GoReleaser takes the version from a tag on the commit. This one stays in the clone: GitHub gets it with the release.
  git tag $next $env.GITHUB_SHA
  build $out $next
  $tags ++= [$next]
}
if ($tags | is-not-empty) {
  # One file, so that one digest answers for every name and every byte handed over.
  let file = $env.RUNNER_TEMP | path join release.tar
  tar --create --file $file --directory $out .
  $"tags=($tags | str join ' ')\ndigest=(open --raw $file | hash sha256)\n" | save --append $env.GITHUB_OUTPUT
}
