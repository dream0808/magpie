package agent

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCindyLink(t *testing.T) {
	link := CindyLink("http://127.0.0.1:3425")
	data, ok := strings.CutPrefix(link, CindyScheme+"v=1&data=")
	if !ok {
		t.Fatalf("link = %s", link)
	}
	b, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Kind, Name, ID string
		Auth           struct{ Method, APIKey string }
		Endpoints      []struct {
			Protocol, BaseURL string
			Targets           []string
		}
	}
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if p.Kind != "custom" || p.ID != "magpie" || p.Auth.Method != "apiKey" || p.Auth.APIKey != "magpie-cindy" || len(p.Endpoints) != 3 {
		t.Fatalf("payload = %+v", p)
	}
	if p.Endpoints[0].BaseURL != "http://127.0.0.1:3425" || p.Endpoints[1].BaseURL != "http://127.0.0.1:3425/v1" {
		t.Fatalf("endpoints = %+v", p.Endpoints)
	}
}

func TestCindyHas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cindy-local-v1.db")
	gw := "http://127.0.0.1:3425"
	if has, known := cindyHas(path, gw); has || !known {
		t.Fatal("no database, yet has magpie or unknown")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE custom_providers (id text PRIMARY KEY, name text, runtimes text DEFAULT '{}')`); err != nil {
		t.Fatal(err)
	}
	if has, known := cindyHas(path, gw); has || !known {
		t.Fatal("empty, yet has magpie or unknown")
	}
	if _, err := db.Exec(`INSERT INTO custom_providers VALUES ('p1', 'Other', '{"codex":{"baseUrl":"https://x"}}')`); err != nil {
		t.Fatal(err)
	}
	if has, _ := cindyHas(path, gw); has {
		t.Fatal("another provider taken for magpie")
	}
	if _, err := db.Exec(`INSERT INTO custom_providers VALUES ('p2', 'Mine', '{"codex":{"baseUrl":"http://127.0.0.1:3425/v1"}}')`); err != nil {
		t.Fatal(err)
	}
	if has, known := cindyHas(path, gw); !has || !known {
		t.Fatal("the gateway's provider not found")
	}
}

// Cindy's global build keeps a database per signed-in account in
// CindyGlobal: magpie added there is added.
func TestCindyAdded(t *testing.T) {
	local, global := t.TempDir(), t.TempDir()
	gw := "http://127.0.0.1:3425"
	if added, known := cindyAdded([]string{local, global}, gw); added || !known {
		t.Fatal("no databases, yet added or unknown")
	}
	db, err := sql.Open("sqlite", filepath.Join(global, "cindy-cmubb4059023mzr0152yezm4r.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE custom_providers (id text PRIMARY KEY, name text, runtimes text DEFAULT '{}');
		INSERT INTO custom_providers VALUES ('magpie-73271b6d', 'Magpie', '{}')`); err != nil {
		t.Fatal(err)
	}
	if added, _ := cindyAdded([]string{local, global}, gw); !added {
		t.Fatal("magpie in an account's database not found")
	}
}

// Cindy closed leaves its WAL-mode database with no -shm beside it, which
// SQLite can't open read-only: magpie in it is still found, and nothing is
// written in Cindy's folder. A file that is no database is unknown, never
// "not added".
func TestCindyHasClosedWALAndUnreadable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cindy-local-v1.db")
	gw := "http://127.0.0.1:3425"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE custom_providers (id text PRIMARY KEY, name text, runtimes text DEFAULT '{}');
		INSERT INTO custom_providers VALUES ('magpie', 'Magpie', '{}')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	before := dirNames(t, dir)
	if has, known := cindyHas(path, gw); !has || !known {
		t.Fatalf("closed WAL database: has %v known %v", has, known)
	}
	if after := dirNames(t, dir); after != before {
		t.Fatalf("Cindy's folder changed: %s -> %s", before, after)
	}
	bad := filepath.Join(dir, "cindy-bad.db")
	if err := os.WriteFile(bad, []byte("not a database, a half-written one"), 0600); err != nil {
		t.Fatal(err)
	}
	if has, known := cindyHas(bad, gw); has || known {
		t.Fatalf("unreadable database: has %v known %v, want unknown", has, known)
	}
	if added, known := cindyAdded([]string{dir}, gw); !added || !known {
		t.Fatal("magpie in one database, beside one unreadable, not found")
	}
	os.Remove(path)
	if added, known := cindyAdded([]string{dir}, gw); added || known {
		t.Fatalf("only an unreadable database: added %v known %v, want unknown", added, known)
	}
}

// #10324: while Cindy runs, its database and its non-empty -wal are
// beside its -shm. Reading them to see whether magpie is added takes the
// row in place, read-only, like any other reader of the running app's log:
// no copy of the database (large enough to be shared, not just copied
// once) is written to the temp folder, every poll included, and a row
// Cindy writes after the first poll is read at once.
func TestCindyHasLiveWALNoCopy(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "cindy-local-v1.db")
	gw := "http://127.0.0.1:3425"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE TABLE custom_providers (id text PRIMARY KEY, name text, runtimes text DEFAULT '{}')`,
		`CREATE TABLE filler (b blob)`,
		// a store large enough that OpenUntouched shares a copy of it
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO filler VALUES (zeroblob(?))`, 17<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO custom_providers VALUES ('p1', 'Other', '{}')`); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path + "-wal"); err != nil || fi.Size() == 0 {
		t.Fatalf("fixture has no live -wal: %v", err)
	}
	if _, err := os.Stat(path + "-shm"); err != nil {
		t.Fatalf("fixture has no -shm: %v", err)
	}
	copies := func() []string {
		ps, _ := filepath.Glob(filepath.Join(tmp, "magpie-*"))
		return ps
	}
	if has, known := cindyHas(path, gw); has || !known {
		t.Fatalf("before the row: has %v known %v", has, known)
	}
	if _, err := db.Exec(`INSERT INTO custom_providers VALUES ('magpie', 'Magpie', '{}')`); err != nil {
		t.Fatal(err)
	}
	for round := range 3 {
		if has, known := cindyHas(path, gw); !has || !known {
			t.Fatalf("round %d: magpie's row in the live log not found (has %v known %v)", round, has, known)
		}
		if left := copies(); len(left) > 0 {
			t.Fatalf("round %d: a copy of Cindy's database was written: %v", round, left)
		}
	}
}

// A log with no -shm beside it (Cindy stopped mid-write) is read from a
// copy, Cindy's folder left exactly as it was, and the copy is gone once
// the read is over.
func TestCindyHasWALWithoutSHM(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	src, dst := t.TempDir(), t.TempDir()
	path := filepath.Join(src, "cindy-local-v1.db")
	gw := "http://127.0.0.1:3425"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE custom_providers (id text PRIMARY KEY, name text, runtimes text DEFAULT '{}')`,
		`PRAGMA journal_mode=WAL`,
		`PRAGMA wal_autocheckpoint=0`,
		`INSERT INTO custom_providers VALUES ('magpie', 'Magpie', '{}')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(dst, "cindy-local-v1.db")
	for _, side := range []string{"", "-wal"} {
		b, err := os.ReadFile(path + side)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target+side, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := dirNames(t, dst)
	if has, known := cindyHas(target, gw); !has || !known {
		t.Fatalf("log without -shm: has %v known %v", has, known)
	}
	if after := dirNames(t, dst); after != before {
		t.Fatalf("Cindy's folder changed: %s -> %s", before, after)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "magpie-*")); len(left) > 0 {
		t.Fatalf("copy left behind: %v", left)
	}
}

func dirNames(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return strings.Join(names, ",")
}
