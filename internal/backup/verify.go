package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"hash"
	"os"
	"strings"

	"photobag/internal/bag"
)

// maxProblems bounds how many problems a report lists.
const maxProblems = 200

// VerifyReport is the outcome of checking a bag or a backup.
type VerifyReport struct {
	Path          string
	SchemaVersion int
	Images        int // in the library and the trash
	Originals     int // image contents read and compared with their hashes
	Files         int // contents of ordinary files, likewise
	Bytes         int64
	Problems      []string
	More          int // problems beyond those listed
}

// OK reports whether nothing was wrong.
func (r *VerifyReport) OK() bool { return len(r.Problems) == 0 }

func (r *VerifyReport) problem(format string, args ...any) {
	if len(r.Problems) >= maxProblems {
		r.More++
		return
	}
	r.Problems = append(r.Problems, fmt.Sprintf(format, args...))
}

// VerifyProgress tells how far a check is.
type VerifyProgress struct {
	Phase       string
	Done, Total int
}

// Verify checks the bag file (or backup) at path without changing or
// upgrading it: the database's structure, that every reference leads
// somewhere, and that each image and file still is what its hash says. An
// error means it could not be checked; damage is in the report.
func Verify(ctx context.Context, path string, progress func(VerifyProgress)) (*VerifyReport, error) {
	if progress == nil {
		progress = func(VerifyProgress) {}
	}
	if st, err := os.Stat(path); err != nil {
		return nil, err
	} else if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var app int64
	r := &VerifyReport{Path: path}
	if err := db.QueryRowContext(ctx, "SELECT application_id, user_version FROM pragma_application_id, pragma_user_version").
		Scan(&app, &r.SchemaVersion); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if app != bag.ApplicationID {
		return nil, fmt.Errorf("%s: %w", path, bag.ErrNotABag)
	}

	progress(VerifyProgress{Phase: "Checking the database"})
	for _, c := range []struct{ pragma, what string }{
		{"integrity_check", "database: %s"},
		{"foreign_key_check", "database: row %[2]s of table %[1]s refers to something missing from %[3]s"},
	} {
		if err := each(ctx, db, "PRAGMA "+c.pragma, func(v []any) {
			if len(v) == 1 && v[0] == "ok" {
				return
			}
			for i := range v {
				v[i] = fmt.Sprint(v[i])
			}
			r.problem(c.what, v[:min(len(v), strings.Count(c.what, "%"))]...)
		}); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.problem("database: %v", err)
		}
	}
	if err := r.contents(ctx, db, progress); err != nil {
		return nil, err
	}
	return r, nil
}

// contents compares what is stored with the hashes it is stored under.
func (r *VerifyReport) contents(ctx context.Context, db *sql.DB, progress func(VerifyProgress)) error {
	fail := func(what string, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.problem("%s: %v", what, err)
		return nil
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM images WHERE purged_at IS NULL").Scan(&r.Images); err != nil {
		if err := fail("images", err); err != nil {
			return err
		}
	}
	if err := each(ctx, db, `SELECT i.id, i.name, bl.id IS NULL FROM images i LEFT JOIN blobs bl ON bl.id = i.blob_id
		WHERE i.purged_at IS NULL AND (bl.id IS NULL OR bl.sha256 != i.sha256)`, func(v []any) {
		if v[2] == int64(1) {
			r.problem("image #%v (%v): its original is missing", v[0], v[1])
		} else {
			r.problem("image #%v (%v): its original is another image's", v[0], v[1])
		}
	}); err != nil {
		if err := fail("images", err); err != nil {
			return err
		}
	}

	type content struct {
		id, size int64
		sha      []byte
	}
	list := func(q string) (out []content, err error) {
		err = each(ctx, db, q, func(v []any) {
			c := content{}
			c.id, _ = v[0].(int64)
			c.size, _ = v[1].(int64)
			c.sha, _ = v[2].([]byte)
			out = append(out, c)
		})
		return out, err
	}
	check := func(what string, c content, h hash.Hash, size int64, err error) error {
		switch {
		case err != nil:
			return fail(what, err)
		case size != c.size:
			r.problem("%s: holds %d bytes instead of %d", what, size, c.size)
		case string(h.Sum(nil)) != string(c.sha):
			r.problem("%s: its bytes have changed (the hash does not match)", what)
		}
		r.Bytes += size
		return nil
	}

	blobs, err := list("SELECT id, size, sha256 FROM blobs ORDER BY id")
	if err != nil {
		if err := fail("originals", err); err != nil {
			return err
		}
	}
	for i, c := range blobs {
		if i%50 == 0 {
			progress(VerifyProgress{Phase: "Checking images", Done: i, Total: len(blobs)})
		}
		var data []byte
		err := db.QueryRowContext(ctx, "SELECT data FROM blobs WHERE id = ?", c.id).Scan(&data)
		h := sha256.New()
		h.Write(data)
		before := len(r.Problems)
		if err := check(fmt.Sprintf("original %d", c.id), c, h, int64(len(data)), err); err != nil {
			return err
		}
		if len(r.Problems) > before {
			r.Problems[before] += usedBy(ctx, db, c.id)
		}
		r.Originals++
	}

	if r.SchemaVersion < 5 {
		return nil // no ordinary files yet
	}
	files, err := list("SELECT id, size, sha256 FROM file_contents WHERE sha256 IS NOT NULL ORDER BY id")
	if err != nil {
		if err := fail("files", err); err != nil {
			return err
		}
	}
	for i, c := range files {
		if i%50 == 0 {
			progress(VerifyProgress{Phase: "Checking files", Done: i, Total: len(files)})
		}
		h, size := sha256.New(), int64(0)
		err := each(ctx, db, fmt.Sprintf("SELECT data FROM file_chunks WHERE content_id = %d ORDER BY seq", c.id), func(v []any) {
			b, _ := v[0].([]byte)
			h.Write(b)
			size += int64(len(b))
		})
		name := ""
		if e := db.QueryRowContext(ctx, "SELECT name FROM files WHERE content_id = ? LIMIT 1", c.id).Scan(&name); e == nil {
			name = " (" + name + ")"
		}
		if err := check(fmt.Sprintf("file content %d%s", c.id, name), c, h, size, err); err != nil {
			return err
		}
		r.Files++
	}
	return nil
}

// usedBy names an image that shows a blob, to help find it in a backup.
func usedBy(ctx context.Context, db *sql.DB, blob int64) string {
	var id int64
	var name string
	err := db.QueryRowContext(ctx, "SELECT id, name FROM images WHERE blob_id = ? ORDER BY id LIMIT 1", blob).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return ""
	}
	return fmt.Sprintf("; used by image #%d (%s)", id, name)
}

// each calls fn with the columns of every row.
func each(ctx context.Context, db *sql.DB, q string, fn func(v []any)) error {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		v, p := make([]any, len(cols)), make([]any, len(cols))
		for i := range v {
			p[i] = &v[i]
		}
		if err := rows.Scan(p...); err != nil {
			return err
		}
		fn(v)
	}
	return rows.Err()
}
