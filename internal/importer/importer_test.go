package importer

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"photobag/internal/bag"
	"photobag/internal/imaging"
	"photobag/internal/library"
	"photobag/internal/query"
	"photobag/internal/testimg"
)

func setup(t *testing.T) (*bag.Bag, string, testimg.Tree) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "photos")
	tree, err := testimg.WriteTree(src, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	b, err := bag.Open(filepath.Join(dir, "test.photobag"), bag.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b, src, tree
}

func TestImportTree(t *testing.T) {
	b, src, tree := setup(t)
	ctx := context.Background()
	var last Progress
	rep, err := Run(ctx, b, src, Options{Recursive: true, TagFolders: true, Tags: []string{"Imported"}}, func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	images := tree.Count("image", "exact-dup", "near-dup", "flat")
	if rep.Added != images {
		t.Errorf("added %d, want %d; report %+v", rep.Added, images, rep.Files)
	}
	if rep.Skipped != tree.Count("unsupported") || rep.Failed != tree.Count("corrupt") {
		t.Errorf("skipped=%d failed=%d; files %+v", rep.Skipped, rep.Failed, rep.Files)
	}
	for _, f := range rep.Files {
		if strings.Contains(f.Path, "secret") {
			t.Errorf("hidden folder was scanned: %s", f.Path)
		}
		if strings.HasSuffix(f.Path, "phone.heic") && !strings.Contains(f.Reason, "HEIC") {
			t.Errorf("heic reason = %q", f.Reason)
		}
	}
	if last.Phase != "done" || last.Done != rep.Found {
		t.Errorf("final progress %+v, found %d", last, rep.Found)
	}

	stats, _ := library.GetStats(ctx, b)
	if stats.Images != int64(images) || stats.Blobs != int64(images-1) {
		t.Errorf("stats images=%d blobs=%d (exact duplicate should share a blob)", stats.Images, stats.Blobs)
	}

	tags, _ := library.ListTags(ctx, b)
	got := map[string]int{}
	for _, tg := range tags {
		got[tg.Name] = tg.Count
	}
	if got["Imported"] != images || got["Party"] != 7 || got["Holiday"] != 3 || got["2019"] != 3 {
		t.Errorf("tag counts %v", got)
	}

	// Portrait is stored rotated with orientation 6: display size is tall.
	ids, _ := library.ListIDs(ctx, b, query.ImageQuery{NameGlob: "portrait*"}, query.Sort{})
	if len(ids) != 1 {
		t.Fatalf("portrait lookup: %v", ids)
	}
	im, _ := library.GetImage(ctx, b, ids[0])
	if im.Width >= im.Height || im.ThumbW >= im.ThumbH {
		t.Errorf("portrait %dx%d thumb %dx%d, want tall", im.Width, im.Height, im.ThumbW, im.ThumbH)
	}
	if im.OriginalPath != "2020/portrait.jpg" {
		t.Errorf("original path %q", im.OriginalPath)
	}

	// Two images named beach.jpg coexist.
	ids, _ = library.ListIDs(ctx, b, query.ImageQuery{NameGlob: "beach.jpg"}, query.Sort{})
	if len(ids) != 2 {
		t.Errorf("want two beach.jpg, got %d", len(ids))
	}
	beach, _ := library.GetImages(ctx, b, ids)
	var dated int
	for _, im := range beach {
		if im.TakenAt != "" {
			dated++
		}
	}
	if dated != 2 {
		t.Errorf("EXIF dates missing: %+v", beach)
	}
}

func TestReimportSkipsIdentical(t *testing.T) {
	b, src, tree := setup(t)
	ctx := context.Background()
	if _, err := Run(ctx, b, src, Options{Recursive: true}, nil); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(ctx, b, src, Options{Recursive: true, SkipIdentical: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	images := tree.Count("image", "exact-dup", "near-dup", "flat")
	if rep.Added != 0 || rep.Skipped != images+tree.Count("unsupported") {
		t.Errorf("reimport added=%d skipped=%d", rep.Added, rep.Skipped)
	}
	// Without the flag, identical files are imported again (sharing blobs).
	rep, err = Run(ctx, b, filepath.Join(src, "2019"), Options{Recursive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 3 {
		t.Errorf("added %d, want 3", rep.Added)
	}
	stats, _ := library.GetStats(ctx, b)
	if stats.Blobs != int64(images-1) {
		t.Errorf("blobs = %d, duplicate imports must not add blobs", stats.Blobs)
	}
}

func TestNonRecursiveAndRemoved(t *testing.T) {
	b, src, _ := setup(t)
	ctx := context.Background()
	rep, err := Run(ctx, b, filepath.Join(src, "2020"), Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 3 { // beach, copy of sunset, portrait (not Party/)
		t.Fatalf("non-recursive added %d", rep.Added)
	}
	ids, _ := library.ListIDs(ctx, b, query.ImageQuery{NameGlob: "portrait.jpg"}, query.Sort{})
	if _, err := library.Trash(ctx, b, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := library.EmptyTrash(ctx, b, nil); err != nil {
		t.Fatal(err)
	}
	rep, err = Run(ctx, b, filepath.Join(src, "2020", "portrait.jpg"), Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 0 || len(rep.Files) != 1 || !strings.Contains(rep.Files[0].Reason, "previously removed") {
		t.Fatalf("expected previously-removed skip, got %+v", rep)
	}
	rep, err = Run(ctx, b, filepath.Join(src, "2020", "portrait.jpg"), Options{IncludeRemoved: true}, nil)
	if err != nil || rep.Added != 1 {
		t.Fatalf("include-removed: %v %+v", err, rep)
	}
}

func TestRefreshRebuildsDerivatives(t *testing.T) {
	b, src, _ := setup(t)
	ctx := context.Background()
	if _, err := Run(ctx, b, filepath.Join(src, "2019"), Options{Recursive: true}, nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := Outdated(ctx, b); n != 0 {
		t.Fatalf("fresh import has %d outdated blobs", n)
	}
	// Simulate an older thumbprint version and a lost thumbnail.
	if _, err := b.W.Exec("UPDATE fingerprints SET version = 0, phash = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.W.Exec("DELETE FROM thumbnails WHERE blob_id = (SELECT min(id) FROM blobs)"); err != nil {
		t.Fatal(err)
	}
	if n, _ := Outdated(ctx, b); n != 3 {
		t.Fatalf("outdated = %d, want 3", n)
	}
	rep, err := Refresh(ctx, b, nil)
	if err != nil || rep.Updated != 3 || rep.Failed != 0 {
		t.Fatalf("refresh: %v %+v", err, rep)
	}
	if n, _ := Outdated(ctx, b); n != 0 {
		t.Fatalf("still outdated: %d", n)
	}
	var zero int
	b.R.QueryRow("SELECT count(*) FROM fingerprints WHERE phash = 0").Scan(&zero)
	if zero != 0 {
		t.Error("thumbprints were not recomputed")
	}
}

// One damaged file fails alone.
func TestImportSurvivesBrokenWebP(t *testing.T) {
	b, src, tree := setup(t)
	if err := os.WriteFile(filepath.Join(src, "broken.webp"), testimg.BrokenWebP(), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), b, src, Options{Recursive: true}, nil)
	if err != nil || rep.Added != tree.Count("image", "exact-dup", "near-dup", "flat") || rep.Failed != tree.Count("corrupt")+1 {
		t.Fatalf("%v: added %d, failed %d", err, rep.Added, rep.Failed)
	}
}

// Contents the bag already has are not kept in memory for writing. When they
// are dropped while the import runs (a generated image is discarded, an
// original replaced), the files are read again.
func TestImportWhenContentsVanish(t *testing.T) {
	b, src, _ := setup(t)
	ctx := context.Background()
	first, err := Run(ctx, b, src, Options{Recursive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dropped := false
	rep, err := Run(ctx, b, src, Options{Recursive: true}, func(p Progress) {
		if p.Phase != "importing" || dropped {
			return
		}
		dropped = true // the bag's contents are known by now
		for _, q := range []string{"UPDATE images SET blob_id = NULL", "DELETE FROM blobs"} {
			if _, err := b.W.Exec(q); err != nil {
				t.Error(err)
			}
		}
	})
	if err != nil || !dropped || rep.Added != first.Added || rep.Failed != first.Failed {
		t.Fatalf("%v: added %d of %d, failed %d", err, rep.Added, first.Added, rep.Failed)
	}
	var whole int
	b.R.QueryRow(`SELECT count(*) FROM images i JOIN blobs bl ON bl.id = i.blob_id AND bl.sha256 = i.sha256
		JOIN fingerprints f ON f.blob_id = bl.id WHERE i.import_id = ?`, rep.ImportID).Scan(&whole)
	if whole != rep.Added {
		t.Errorf("%d of %d images have their contents", whole, rep.Added)
	}
}

// A file whose contents are gone from the bag and from the disk fails
// without taking the rest of its batch along.
func TestVanishedFileFailsAlone(t *testing.T) {
	b, src, _ := setup(t)
	good, changed := filepath.Join(src, "good.jpg"), filepath.Join(src, "changed.jpg")
	data := testimg.JPEG(testimg.Scene(5, 80, 60), 90, testimg.EXIF{})
	other := testimg.JPEG(testimg.Scene(6, 80, 60), 90, testimg.EXIF{})
	os.WriteFile(good, data, 0o644)
	os.WriteFile(changed, data, 0o644)
	r := &run{b: b, root: src, progress: func(Progress) {}, blobs: map[[32]byte]bool{}, tagCache: map[string]int64{}}
	if err := r.begin(context.Background()); err != nil {
		t.Fatal(err)
	}
	it := func(path string, data []byte) *item {
		return &item{f: file{path: path, rel: filepath.Base(path)}, sha: sha256.Sum256(data), format: imaging.JPEG, width: 80, height: 60}
	}
	r.flush([]*item{it(filepath.Join(src, "missing.jpg"), other), it(changed, other), it(good, data)})
	if r.writeErr != nil || r.report.Added != 1 || r.report.Failed != 2 || r.prog.Done != 3 {
		t.Fatalf("%v %+v", r.writeErr, r.report)
	}
	for _, f := range r.report.Files {
		if !strings.Contains(f.Reason, "could not be read again") {
			t.Errorf("%s: %s", f.Path, f.Reason)
		}
	}
}
