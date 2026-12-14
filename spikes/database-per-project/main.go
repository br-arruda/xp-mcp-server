package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const schema = `
CREATE TABLE IF NOT EXISTS records (
	id INTEGER PRIMARY KEY,
	type TEXT NOT NULL,
	label TEXT NOT NULL,
	status TEXT NOT NULL,
	document TEXT NOT NULL CHECK (json_valid(document))
)`

func main() {
	if len(os.Args) < 2 {
		fail(errors.New("usage: probe json|seed|list|cross|race|write ..."))
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "json":
		err = checkFeatures(args[0])
	case "seed":
		err = seed(args[0], atoi(args[1]))
	case "list":
		err = list(args[0])
	case "cross":
		err = cross(args[0], args[1])
	case "race":
		err = race(args[0], args[1], atoi(args[2]), atoi(args[3]))
	case "write":
		err = write(args[0], atoi(args[1]), atoi(args[2]), args[3])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		fail(err)
	}
	return n
}

func openWritable(path string, busyMillis int) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(%d)&_txlock=immediate", path, busyMillis)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	return db, nil
}

func openReadOnly(path string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+path+"?mode=ro")
}

func checkFeatures(path string) error {
	db, err := openWritable(path, 5000)
	if err != nil {
		return err
	}
	defer db.Close()
	var version, journal string
	var busy int
	if err := db.QueryRow(`SELECT sqlite_version()`).Scan(&version); err != nil {
		return err
	}
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journal); err != nil {
		return err
	}
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busy); err != nil {
		return err
	}
	fmt.Printf("sqlite_version=%s journal_mode=%s busy_timeout=%d\n", version, journal, busy)

	_, err = db.Exec(`INSERT INTO records (type, label, status, document) VALUES ('story', '14a', 'open', ?)`,
		`{"points":"Spike 2h","criteria":["a","b"],"theme":"storage"}`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO records (type, label, status, document) VALUES ('story', 'B1', 'open', 'not json')`)
	fmt.Printf("insert of invalid JSON refused by CHECK(json_valid): %v\n", err != nil)

	var points string
	var criteria int
	if err := db.QueryRow(`SELECT json_extract(document, '$.points'), json_array_length(document, '$.criteria') FROM records WHERE label = '14a'`).Scan(&points, &criteria); err != nil {
		return err
	}
	fmt.Printf("json_extract points=%q json_array_length criteria=%d\n", points, criteria)

	rows, err := db.Query(`SELECT value FROM records, json_each(records.document, '$.criteria') WHERE label = '14a'`)
	if err != nil {
		return err
	}
	var each []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		each = append(each, v)
	}
	rows.Close()
	fmt.Printf("json_each criteria=%v\n", each)

	var patched string
	if err := db.QueryRow(`SELECT json_set(document, '$.theme', 'db') ->> '$.theme' FROM records WHERE label = '14a'`).Scan(&patched); err != nil {
		return err
	}
	fmt.Printf("json_set and ->> theme=%q\n", patched)
	return nil
}

func seed(repository string, projects int) error {
	for i := 1; i <= projects; i++ {
		status := "open"
		if i%3 == 0 {
			status = "closed"
		}
		name := fmt.Sprintf("project-%02d", i)
		db, err := openWritable(filepath.Join(repository, name, "xp.db"), 5000)
		if err != nil {
			return err
		}
		_, err = db.Exec(`INSERT INTO records (type, label, status, document) VALUES ('project', ?, ?, '{}')`, name, status)
		if err == nil {
			for s := 1; s <= 20; s++ {
				_, err = db.Exec(`INSERT INTO records (type, label, status, document) VALUES ('story', ?, 'open', '{"points":2}')`, strconv.Itoa(s))
				if err != nil {
					break
				}
			}
		}
		db.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func list(repository string) error {
	start := time.Now()
	entries, err := os.ReadDir(repository)
	if err != nil {
		return err
	}
	var open, closed []string
	for _, entry := range entries {
		path := filepath.Join(repository, entry.Name(), "xp.db")
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		db, err := openReadOnly(path)
		if err != nil {
			return err
		}
		var status string
		err = db.QueryRow(`SELECT status FROM records WHERE type = 'project'`).Scan(&status)
		db.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if status == "open" {
			open = append(open, entry.Name())
		} else {
			closed = append(closed, entry.Name())
		}
	}
	elapsed := time.Since(start)
	fmt.Printf("projects=%d open=%d closed=%d elapsed=%s per_project=%s\n",
		len(open)+len(closed), len(open), len(closed), elapsed.Round(time.Microsecond),
		(elapsed / time.Duration(max(1, len(open)+len(closed)))).Round(time.Microsecond))
	return nil
}

func cross(reader, other string) error {
	own, err := openWritable(reader, 5000)
	if err != nil {
		return err
	}
	defer own.Close()

	start := time.Now()
	foreign, err := openReadOnly(other)
	if err != nil {
		return err
	}
	var count int
	if err := foreign.QueryRow(`SELECT count(*) FROM records WHERE type = 'story'`).Scan(&count); err != nil {
		return err
	}
	_, writeErr := foreign.Exec(`INSERT INTO records (type, label, status, document) VALUES ('story', 'x', 'open', '{}')`)
	foreign.Close()
	fmt.Printf("second handle mode=ro: stories=%d write refused=%v (%v) elapsed=%s\n",
		count, isCode(writeErr, sqlite3.SQLITE_READONLY), writeErr, time.Since(start).Round(time.Microsecond))

	start = time.Now()
	conn, err := own.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), `ATTACH DATABASE ? AS other`, "file:"+other+"?mode=ro"); err != nil {
		return err
	}
	var joined int
	err = conn.QueryRowContext(context.Background(),
		`SELECT count(*) FROM main.records m JOIN other.records o ON o.label = m.label WHERE m.type = 'story' AND o.type = 'story'`).Scan(&joined)
	if err != nil {
		return err
	}
	_, writeErr = conn.ExecContext(context.Background(), `INSERT INTO other.records (type, label, status, document) VALUES ('story', 'x', 'open', '{}')`)
	fmt.Printf("ATTACH mode=ro: joined stories=%d write refused=%v (%v) elapsed=%s\n",
		joined, isCode(writeErr, sqlite3.SQLITE_READONLY), writeErr, time.Since(start).Round(time.Microsecond))
	if _, err := conn.ExecContext(context.Background(), `DETACH DATABASE other`); err != nil {
		return err
	}
	return nil
}

func isCode(err error, code int) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == code
}

func race(first, second string, writes, busyMillis int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	startAt := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixMilli(), 10)
	var children []*exec.Cmd
	var outputs []*strings.Builder
	for _, path := range []string{first, second} {
		if _, err := openWritableAndClose(path); err != nil {
			return err
		}
		out := &strings.Builder{}
		cmd := exec.Command(self, "write", path, strconv.Itoa(writes), strconv.Itoa(busyMillis), startAt)
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			return err
		}
		children = append(children, cmd)
		outputs = append(outputs, out)
	}
	for i, cmd := range children {
		waitErr := cmd.Wait()
		fmt.Printf("pid=%d %s", cmd.Process.Pid, outputs[i].String())
		if waitErr != nil {
			return waitErr
		}
	}
	return nil
}

func openWritableAndClose(path string) (bool, error) {
	db, err := openWritable(path, 5000)
	if err != nil {
		return false, err
	}
	return true, db.Close()
}

func write(path string, writes, busyMillis int, startAt string) error {
	db, err := openWritable(path, busyMillis)
	if err != nil {
		return err
	}
	defer db.Close()
	at, err := strconv.ParseInt(startAt, 10, 64)
	if err != nil {
		return err
	}
	time.Sleep(time.Until(time.UnixMilli(at)))

	var ok, busy, waited int
	var longestWait time.Duration
	start := time.Now()
	for i := 0; i < writes; i++ {
		begin := time.Now()
		tx, err := db.Begin()
		if err != nil {
			if isCode(err, sqlite3.SQLITE_BUSY) {
				busy++
				continue
			}
			return err
		}
		acquired := time.Since(begin)
		if acquired > time.Millisecond {
			waited++
		}
		longestWait = max(longestWait, acquired)
		_, err = tx.Exec(`INSERT INTO records (type, label, status, document) VALUES ('story', ?, 'open', '{"points":1}')`, strconv.Itoa(i))
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
		if err != nil {
			if isCode(err, sqlite3.SQLITE_BUSY) {
				busy++
				continue
			}
			return err
		}
		ok++
	}
	fmt.Printf("file=%s busy_timeout=%dms ok=%d busy=%d waited_over_1ms=%d longest_wait=%s elapsed=%s\n",
		filepath.Base(filepath.Dir(path)), busyMillis, ok, busy, waited, longestWait.Round(time.Microsecond), time.Since(start).Round(time.Millisecond))
	return nil
}
