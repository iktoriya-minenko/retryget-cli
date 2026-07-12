package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReadURLsSkipsCommentsAndBlanks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	body := "# targets\n\nhttps://one.test/a\n  https://two.test/b  \n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	urls, err := readURLs(path)
	if err != nil {
		t.Fatalf("readURLs: %v", err)
	}
	if len(urls) != 2 {
		t.Fatalf("got %d urls, want 2", len(urls))
	}
	if urls[1] != "https://two.test/b" {
		t.Fatalf("unexpected second url %q", urls[1])
	}
}

func TestReadURLsRejectsEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	if err := os.WriteFile(path, []byte("# nothing here\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := readURLs(path); err == nil {
		t.Fatal("expected an error for a file without urls")
	}
}

func TestRunReportsFailureExitCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	if err := os.WriteFile(path, []byte(server.URL+"\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var out, errOut bytes.Buffer
	code := run([]string{"--attempts", "2", path}, &out, &errOut)
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte("1 of 1 URLs failed")) {
		t.Fatalf("unexpected stderr %q", errOut.String())
	}
}
