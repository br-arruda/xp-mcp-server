(go test -json -timeout 30m -coverpkg ./... -coverprofile part.out ...($env.TESTS | split row ' ')
  | tee { save --force --raw tests.json }
  | lines
  | each {|line|
      let entry = try { $line | from json --strict } catch { {Output: $"($line)\n"} }
      if $entry.Test? == null and $entry.Output? != null { print --no-newline $entry.Output }
    }
  | ignore)
