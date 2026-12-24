package server

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"photobag/internal/bag"
	"photobag/internal/files"
)

// A zip that fails half-way must reach the browser as a failed download,
// not as a zip that looks finished.
func TestZipFailureBreaksDownload(t *testing.T) {
	dir := t.TempDir()
	b, err := bag.Open(filepath.Join(dir, "z.photobag"), bag.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	data := make([]byte, 5<<20)
	rand.Read(data)
	os.WriteFile(filepath.Join(dir, "big.bin"), data, 0o644)
	if _, err := files.Import(context.Background(), b, filepath.Join(dir, "big.bin"), 0, "", nil); err != nil {
		t.Fatal(err)
	}
	s := New(b, Config{NoToken: true, KeyStore: filepath.Join(dir, "k.json"), TaggerDir: filepath.Join(dir, "t")})
	defer s.cancel()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	get := func(q string) (*http.Response, []byte, error) {
		res, err := http.Get(srv.URL + "/api/files/zip" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		return res, body, err
	}
	if res, body, err := get(""); err != nil || res.StatusCode != 200 || len(body) < len(data) {
		t.Fatalf("a good zip: %v %v, %d bytes", res.Status, err, len(body))
	}
	if res, _, _ := get("?id=999&id=998"); res.StatusCode != 404 || res.Header.Get("Content-Disposition") != "" {
		t.Errorf("unknown files: %v %v", res.Status, res.Header)
	}
	if _, err := b.W.Exec("DELETE FROM file_chunks WHERE seq = 4"); err != nil {
		t.Fatal(err)
	}
	if res, body, err := get(""); err == nil {
		t.Errorf("a broken zip looks finished: %v, %d bytes", res.Status, len(body))
	}
}
