// Prints the configuration that Claude Code wrote, without what identifies the account or the machine.
const fs = require('fs');
const os = require('os');
const path = require('path');

const file = path.join(os.homedir(), '.claude.json');
if (!fs.existsSync(file)) {
  console.log('SPIKE-09: there is no ' + file);
  process.exit(0);
}
const written = JSON.parse(fs.readFileSync(file, 'utf8'));
for (const key of ['userID', 'oauthAccount', 'anonymousId', 'machineId']) {
  delete written[key];
}
console.log('SPIKE-09: top-level keys of .claude.json: ' + Object.keys(written).join(', '));
console.log('SPIKE-09: mcpServers of the person: ' + JSON.stringify(written.mcpServers));
for (const [project, kept] of Object.entries(written.projects || {})) {
  console.log('SPIKE-09: project key ' + JSON.stringify(project) + ' -> mcpServers ' + JSON.stringify(kept.mcpServers));
}
