**What do I have to do?** Before updating, update on your other computers any xp older than 0.9.0: it does not see version 5 of the files and goes on writing. The first item put in the backlog, or marked for refinement, raises the files to that version, and an xp from 0.9.0 to 0.22.0 then only reads them, until you update it. Afterwards, on each computer where you accepted the git hooks of the records, say whether you accept the new ones: until then xp writes nothing.

**What works in another way?** `xp create story` with no iteration was refused, and now puts the story in the backlog. The tool `change_item_iteration` takes `numbers`, a list, and no version.

**Why update?** An idea waits in the backlog, in no iteration, with only a title, and is never offered as the next to do. The skill plans iterations from there, and `xp move --iteration 7 12 15 18` moves many items at once.
