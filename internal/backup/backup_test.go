package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"photobag/internal/bag"
	"photobag/internal/files"
	"photobag/internal/importer"
	"photobag/internal/testimg"
)

func setup(t *testing.T) (*bag.Bag, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "it's 100% #1") // names that need care in SQL and URLs
	src := filepath.Join(dir, "photos")
	if _, err := testimg.WriteTree(src, 0.1); err != nil {
		t.Fatal(err)
	}
	b, err := bag.Open(filepath.Join(dir, "a.photobag"), bag.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	ctx := context.Background()
	if _, err := importer.Run(ctx, b, src, importer.Options{Recursive: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte(strings.Repeat("A note.\n", 300_000)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Import(ctx, b, filepath.Join(dir, "note.md"), 0, "", nil); err != nil {
		t.Fatal(err)
	}
	return b, dir
}

func TestVerify(t *testing.T) {
	b, dir := setup(t)
	ctx := context.Background()
	check := func(path string) *VerifyReport {
		t.Helper()
		r, err := Verify(ctx, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// While it is open, and as a backup.
	if r := check(b.Path); !r.OK() || r.Images == 0 || r.Originals == 0 || r.Files != 1 {
		t.Fatalf("a good bag: %+v", r)
	}
	dest := filepath.Join(dir, "backup.photobag")
	if _, err := To(ctx, b, dest); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(dest)
	if r := check(dest); !r.OK() || r.Originals == 0 {
		t.Fatalf("a good backup: %+v", r)
	}
	if after, _ := os.ReadFile(dest); string(after) != string(before) {
		t.Error("checking a backup changed it")
	}

	for _, q := range []string{
		"UPDATE blobs SET data = zeroblob(size) WHERE id = 1",
		"UPDATE blobs SET data = x'00' WHERE id = 2",
		"UPDATE images SET blob_id = NULL WHERE id = 5",
		"UPDATE file_chunks SET data = zeroblob(length(data)) WHERE seq = 1",
	} {
		if _, err := b.W.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r := check(b.Path)
	all := strings.Join(r.Problems, "\n")
	for _, want := range []string{"original 1: its bytes have changed", "used by image #", "original 2: holds 1 bytes", "image #5", "(note.md): its bytes have changed"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
	if len(r.Problems) != 4 {
		t.Errorf("%d problems:\n%s", len(r.Problems), all)
	}

	// Bytes overwritten on disk, as a failing drive does.
	raw := before
	for i := len(raw) / 3; i < len(raw)/3+60_000; i++ {
		raw[i] = 0xAA
	}
	broken := filepath.Join(dir, "broken.photobag")
	os.WriteFile(broken, raw, 0o644)
	if r, err := Verify(ctx, broken, nil); err == nil && r.OK() {
		t.Error("a damaged file passed")
	}
	junk := filepath.Join(dir, "junk.photobag")
	os.WriteFile(junk, []byte(strings.Repeat("not a database ", 100)), 0o644)
	if _, err := Verify(ctx, junk, nil); err == nil {
		t.Error("junk passed")
	}
}

func TestCompact(t *testing.T) {
	b, dir := setup(t)
	ctx := context.Background()
	if _, err := b.W.Exec("UPDATE images SET blob_id = NULL; DELETE FROM blobs"); err != nil {
		t.Fatal(err)
	}
	before, after, err := Compact(ctx, b)
	if err != nil || after >= before {
		t.Fatalf("%d -> %d: %v", before, after, err)
	}
	var temp string
	if err := b.W.QueryRow("PRAGMA temp_store_directory").Scan(&temp); err == nil && temp != "" {
		t.Errorf("temporary files still go to %q", temp)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "etilqs*"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestCompactTemp(t *testing.T) {
	const mb = 1 << 20
	s := bag.FileStats{SizeBytes: 1200 * mb, FreeBytes: 200 * mb, JournalMode: bag.JournalWAL} // 1000 MB used
	free := map[string]uint64{}
	same := false
	defer func(f func(string) (uint64, error), v func(a, b string) bool) { diskFree, sameVolume = f, v }(diskFree, sameVolume)
	diskFree = func(dir string) (uint64, error) {
		if n, ok := free[dir]; ok {
			return n * mb, nil
		}
		return 0, errors.New("unknown")
	}
	sameVolume = func(a, b string) bool { return same }
	for _, tc := range []struct {
		beside, temp uint64
		same         bool
		want         string
		fails        bool
	}{
		{beside: 5000, temp: 10, want: "bag"},               // the usual case: a small temporary drive
		{beside: 1500, temp: 5000, want: ""},                // room for one copy on each
		{beside: 1500, temp: 1500, same: true, fails: true}, // one drive, not two
		{beside: 1500, temp: 500, fails: true},
		{beside: 500, temp: 5000, fails: true},
	} {
		free["bag"], free["temp"], same = tc.beside, tc.temp, tc.same
		got, err := compactTemp(s, "bag", "temp")
		if got != tc.want || (err != nil) != tc.fails {
			t.Errorf("%+v: %q %v", tc, got, err)
		}
	}
	delete(free, "bag")
	if got, err := compactTemp(s, "bag", "temp"); got != "" || err != nil {
		t.Errorf("unknown free space: %q %v", got, err)
	}
}
