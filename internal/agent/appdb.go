package agent

import (
	"database/sql"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/sqlitedb"
)

// openAppDB opens another app's SQLite database at path to read a row of
// it. Where SQLite can read it without adding a file to the app's folder,
// it is read in place, read-only: immutable with no log to replay, or
// through the -shm of a log a running app keeps (sqlitedb.OpenReadOnly),
// so polling an agent's status copies no database. A log with no -shm
// beside it, or a read-only open that fails, is read from a snapshot of
// the database and its log (sessions.OpenUntouched), which leaves the
// app's folder as it was (#10324).
func openAppDB(path string) (*sql.DB, func(), error) {
	db, done, err := sqlitedb.OpenReadOnly(path, sqlitedb.WALState(path))
	if err == nil {
		return db, done, nil
	}
	return sessions.OpenUntouched(path)
}
