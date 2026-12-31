# The place where the code of this clone is tried, all of it inside the clone: `bin/dev`, and what the assistants read
# only in the folders of a repository.

# Where Claude Code and Codex read the servers of a repository.
const servers = [[file table]; [.mcp.json mcpServers] [.codex/config.toml mcp_servers]]

# What goes from the home of trial to where Claude Code and Codex read the skills and the agents of a repository. By its
# names, because that home may also have the skill `xp`, whose agents would come before the released ones of the person.
const copies = [
  [from to names];
  [.agents/skills .claude/skills [xp-dev xp-dev-backlog xp-dev-contract xp-dev-wave]]
  [.agents/skills .agents/skills [xp-dev xp-dev-backlog xp-dev-contract xp-dev-wave]]
  [.claude/agents .claude/agents [xp-dev-writer.md xp-dev-reviewer.md]]
  [.codex/agents .codex/agents [xp-dev-writer.toml xp-dev-reviewer.toml]]
]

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
  for one in $copies {
    mkdir $one.to
    for name in $one.names { cp --recursive ($home | path join $one.from $name) $one.to }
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
  # In a worktree Claude Code reads the skills and the agents of the main checkout only when it has no folder of its own.
  for folder in [.claude/skills .claude/agents .claude .agents/skills .agents .codex/agents .codex bin] {
    if ($folder | path exists) and (ls --all $folder | is-empty) { rm $folder }
  }
}

def remove-copies [] {
  for one in $copies {
    for name in $one.names { rm --recursive --force ($one.to | path join $name) }
  }
}

def main [] { help main }
