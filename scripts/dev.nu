# The place where the code of this clone is tried, all of it inside the clone: `bin/dev`, and what the assistants read
# only in the folders of a repository.

# Where Claude Code and Codex read the servers of a repository.
const servers = [[file table]; [.mcp.json mcpServers] [.codex/config.toml mcp_servers]]

def "main install" [] {
  let place = $env.PWD | path join bin dev
  let home = $place | path join home
  go build -o bin/dev/ ./cmd/xp-dev
  go build -o bin/dev/home/ ./cmd/xp
  "[user]\n\tname = trial\n\temail = trial@example.com\n" | save --force ($home | path join .gitconfig)

  let xp = $place | path join $"xp-dev(go env GOEXE)"
  # Before the agents, which ask for the tools of the server by the names that it is registered by.
  for one in $servers {
    mkdir ($one.file | path dirname)
    let kept = if ($one.file | path exists) { open $one.file } else { {} }
    $kept | upsert ([$one.table xp-dev] | into cell-path) {command: $xp, args: [mcp]} | save --force $one.file
  }
  ^$xp setup --only skill --skill-name xp-dev
  # Without it xp refuses the first project and gives the command that confirms git as one of `xp`, which here is the
  # released one, with the configuration of the person.
  ^$xp edit settings --program $"git=(which git | get 0.path)"

  # Copies, because Windows makes a link only for an administrator or in its Developer Mode.
  remove-copies
  for one in [[from to]; [.agents/skills .claude/skills] [.agents/skills .agents/skills] [.claude/agents .claude/agents] [.codex/agents .codex/agents]] {
    mkdir $one.to
    for each in (ls ($home | path join $one.from)) { cp --recursive $each.name $one.to }
  }
  print $"xp-dev is at ($xp), and tries this clone with the records in ($home)"
}

def "main remove" [] {
  remove-copies
  rm --recursive --force bin/dev
  for one in ($servers | where ($it.file | path exists)) {
    let kept = open $one.file | reject --optional ([$one.table xp-dev] | into cell-path)
    if $kept in [{} {($one.table): {}}] { rm $one.file } else { $kept | save --force $one.file }
  }
}

def remove-copies [] {
  for copy in (glob "{.agents,.claude,.codex}/{skills,agents}/xp-dev*") { rm --recursive $copy }
}

def main [] { help main }
