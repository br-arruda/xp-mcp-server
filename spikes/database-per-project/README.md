# Spike: one database file per project, does it hold?

Time box: 30 minutes, on 2026-12-13. The code here is throwaway; nothing in it is meant to be
promoted.

## Question

With one SQLite file per project, laid out as `<base>/<organization>/<repository>/<project>/xp.db`,
can the server list the projects of a repository and know which are open, let one project read
the records of another, and let two processes write to two projects without one blocking the
other, using the cgo-free driver, which must also offer the JSON functions ADR-004 depends on?

## Answer

Yes. `modernc.org/sqlite` has the JSON functions, WAL and `busy_timeout`; walking the folders and
opening each file read-only lists 50 projects in about 12 ms; a second read-only handle or an
`ATTACH ... mode=ro` both read another project and refuse writes to it; and two processes on two
files never touch each other, while two processes on one file fail most writes without a busy
timeout and serialize with one. The cost, compared with one file per repository, is that what
belongs to the repository and not to a project (the list of projects, the permission for one
project to read another) has no database to live in and has to come from the folder layout or
from each project's own file.

## What was proven

Versions: Go 1.27.4, `modernc.org/sqlite` v1.64.0 (SQLite 3.54.1), Linux under WSL2, 4 CPUs.
`$W` is a disposable directory under `/tmp`, outside this repository; `$P` is this spike built
with `go build -o $P .`. The organization is `acme`, the repository `sample`, and the projects
`feature-a`, `feature-b` and `project-01` to `project-50`. Every file is opened with
`file:<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(<ms>)&_txlock=immediate`, except
where `mode=ro` is said. Each record has the columns `id`, `type`, `label`, `status` and a
`document` with `CHECK (json_valid(document))`.

1. **The cgo-free driver has WAL, `busy_timeout` and the JSON functions** (the ADR-004 risk).
   `$P json $W/acme/sample/feature-a/xp.db`
   Result: `sqlite_version=3.54.1 journal_mode=wal busy_timeout=5000`; an insert of `not json`
   is refused by `CHECK(json_valid)`; `json_extract points="Spike 2h"`,
   `json_array_length criteria=2`, `json_each criteria=[a b]`, `json_set` with `->>` gives
   `theme="db"`.

2. **Listing the projects of a repository and which are open needs only the folders and one
   read-only query per file.** The listing reads the directory of the repository, skips folders
   without `xp.db`, opens each file with `mode=ro` and reads the status of its `project` record.
   `$P seed $W/r<n>/acme/sample <n> && $P list $W/r<n>/acme/sample`, twice for each `n`, each
   run a new process; every third project is closed and each has 20 stories.
   Result: 1 project, `elapsed=447µs` and `443µs`; 10 projects (7 open, 3 closed),
   `3.018ms` and `2.739ms`; 50 projects (34 open, 16 closed), `12.353ms` and `11.481ms`, about
   0.25 ms per project, linear.

3. **One project reads another through a second read-only handle.**
   `$P cross $W/r10/acme/sample/project-01/xp.db $W/r10/acme/sample/project-02/xp.db`
   Result: `second handle mode=ro: stories=20 write refused=true (attempt to write a readonly database (8)) elapsed=330µs`.

4. **One project reads another through `ATTACH DATABASE` with a `mode=ro` URI, and can join
   both in one query.** Same run as 3, on one pinned connection of `project-01`.
   Result: `ATTACH mode=ro: joined stories=20 write refused=true (attempt to write a readonly database (8)) elapsed=272µs`.

5. **Two processes writing one project each do not block each other, with or without a busy
   timeout.** `race` starts two child processes of the probe that begin at the same instant and
   each commit 2000 single-insert transactions.
   `$P race $W/race0/acme/sample/feature-a/xp.db $W/race0/acme/sample/feature-b/xp.db 2000 0`
   Result: both `ok=2000 busy=0 waited_over_1ms=0`, longest wait `181µs` and `106µs`, `53ms`
   and `52ms`. With `busy_timeout=5000`: both `ok=2000 busy=0`, `53ms` each.

6. **Two processes writing the same file collide: without a busy timeout most writes fail,
   with one they all succeed by waiting their turn.**
   `$P race $W/same0/acme/sample/feature-a/xp.db $W/same0/acme/sample/feature-a/xp.db 2000 0`
   Result: `ok=389 busy=1611` and `ok=356 busy=1644`, so 3255 of 4000 writes failed with
   `SQLITE_BUSY`. With `busy_timeout=5000`: both `ok=2000 busy=0`; one process waited
   `53.698ms` once, the length of the other's whole run, and finished in `102ms` against `52ms`.

7. **A read-only open of a WAL file leaves `xp.db-shm` and `xp.db-wal` next to it.**
   `ls $W/r10/acme/sample/project-02/` after runs 2 and 3.
   Result: `xp.db xp.db-shm xp.db-wal`.

8. **Documentation read before the experiment, consistent with the runs.**
   - `modernc.org/sqlite` `Driver.Open`: `_pragma`, `_busy_timeout`, `_journal_mode` and
     `_txlock` are DSN keys; `mode=ro` takes effect only in a name that starts with `file:`,
     fails instead of creating a missing file, and a `_journal_mode=WAL` on a file not yet in
     WAL fails a `mode=ro` open with `SQLITE_READONLY`.
   - SQLite, "ATTACH DATABASE": in WAL mode a transaction that writes two attached files is
     atomic only within each file. SQLite, "URI filenames": the `mode` of the main file is not
     carried to attached files, so each `ATTACH` needs its own `mode=ro`.

## What was not checked, and why

1. **The one-file-per-repository alternative was not measured.** Listing there is one query on
   one file, so it is expected to be well under the 0.45 ms of a single project here; the
   comparison below is reasoned, not measured.
2. **Readers while a project is being written, and a reader of a project whose server holds a
   long transaction.** WAL readers do not block writers by design; not run within the time box.
3. **A read-only open when the folder or the `-shm` file is not writable,** and listing while a
   project is being created (a folder without a finished `xp.db`, or a file without its
   `project` record). Proof 7 shows a reader needs the `-shm`; how it fails without write access
   to the folder was not run.
4. **Hundreds of projects, a slow disk, macOS.** Only up to 50 projects, on Linux, on a local
   disk were run; the listing is linear, so 500 projects would take about 0.1 s by extrapolation.
5. **Contention between two goroutines of one process,** and how the server should size its
   connection pool. Only separate processes were run, as asked; each opened one connection.
6. **Whether `CHECK (json_valid(...))` or the server's own validation is the better home for
   the document check.** Proof 1 only shows the function is there.

## What this changes in the next stories

**Creation of the project database**

- ADR-004's path, `~/.local/share/xp/<organization>/<repository>/xp.db`, gains a project level:
  `<organization>/<repository>/<project>/xp.db`. That is an amendment of ADR-004 for the owner to
  record, not taken here.
- The ADR-004 risk is closed: the JSON functions exist in the cgo-free driver. The test the ADR
  planned for the first database story stays, as a guard against a driver upgrade.
- Every connection sets `busy_timeout` and WAL, and write transactions start `IMMEDIATE`.
  Proof 6 shows that without a busy timeout two agents on the same project lose most writes;
  the acceptance criterion is "two processes writing the same project both succeed".

**Listing the projects of a repository**

- No repository file is needed: the list is the folders of the repository that hold an
  `xp.db`, and open or closed is the status of the `project` record in each. The cost is about
  0.25 ms per project; a test must cover a folder without a database (skipped) and a closed
  project.
- The project record must exist from the creation of the file, in the same transaction as the
  schema, so a lister never finds a database without it (unchecked item 3).
- A reader must open with `mode=ro` and never pass `journal_mode(WAL)` (proof 8); creating the
  file and setting WAL is only the writer's job.

**One project reading another**

- The simpler way is a second read-only handle: it needs nothing but the path and keeps each
  connection on one file. `ATTACH` is needed only to join records of two projects in one query;
  it requires a pinned connection, its own `mode=ro` in the URI, and a `DETACH` afterwards, and
  it gives no atomic write across files in WAL, which does not matter because the other project
  is read-only.
- Where the permission for one project to read another lives has no natural home without a
  repository file. With a file per project it can live in the reading project's own file (a
  link record naming the other project) or be implied by sharing the repository. That is a
  decision for the owner before the story that reads another project is written.

**Cost compared with one file per repository**

- Per project: isolation (a corrupted file or a backup is one project), no contention between
  projects (proof 5), and closing a project can freeze its file. Per repository: listing and
  cross-project reads are one query on one file, the permission has a table to live in, and
  links between projects can use foreign keys; but two agents on two projects of the same
  repository share one write lock, which proof 6 shows serializes them.
- In code, the per-project layout adds one function that walks the folders, one that opens
  another project read-only, and the rule that a project's folder name is its identity; the
  per-repository layout adds a `project` column to every table and to every query and index.
