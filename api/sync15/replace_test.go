package sync15

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/juruen/rmapi/config"
	"github.com/juruen/rmapi/model"
	"github.com/juruen/rmapi/transport"
)

func TestReplaceDocumentFiles(t *testing.T) {
	// Sync saves the tree to the user's cache folder.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	var writes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/root" {
			writes = append(writes, "blob")
			return
		}
		writes = append(writes, "root")
		var req model.BlobRootStorageRequest
		json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(model.BlobRootStorageResponse{Hash: req.Hash, Generation: req.Generation + 1})
	}))
	defer srv.Close()

	blobUrl, rootPut := config.BlobUrl, config.RootPut
	defer func() { config.BlobUrl, config.RootPut = blobUrl, rootPut }()
	config.BlobUrl, config.RootPut = srv.URL+"/files/", srv.URL+"/root"

	dir := t.TempDir()
	pdf, content := filepath.Join(dir, "doc.pdf"), filepath.Join(dir, "doc.content")
	for _, p := range []string{pdf, content} {
		if err := os.WriteFile(p, []byte("new "+p), 0600); err != nil {
			t.Fatal(err)
		}
	}

	oldHash := "0f83178c4ebe6a60fae0360b74916ee9e1faa5de1c56ab3481eccdc5cb98754f"
	newCtx := func(exts ...string) (*ApiCtx, *BlobDoc) {
		doc := NewBlobDoc("doc", "id", "DocumentType", "")
		for _, ext := range exts {
			doc.Files = append(doc.Files, &Entry{DocumentID: "id." + ext, Hash: oldHash})
		}
		client := transport.CreateHttpClientCtx(model.AuthTokens{})
		return &ApiCtx{blobStorage: NewBlobStorage(&client), hashTree: &HashTree{Docs: []*BlobDoc{doc}}}, doc
	}

	ctx, doc := newCtx("pdf", "content", "metadata")
	if err := ctx.ReplaceDocumentFiles("id", []string{pdf, content}, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range doc.Files {
		if replaced := f.Hash != oldHash; replaced != (f.DocumentID != "id.metadata") {
			t.Errorf("%s: replaced = %v", f.DocumentID, replaced)
		}
	}
	for i, w := range writes {
		if (w == "root") != (i == len(writes)-1) {
			t.Fatalf("expected one root write, after every blob, got %v", writes)
		}
	}

	// A document without a .content file: nothing may change.
	writes = nil
	ctx, doc = newCtx("pdf")
	if err := ctx.ReplaceDocumentFiles("id", []string{pdf, content}, false); err == nil {
		t.Fatal("expected an error for a file the document does not have")
	}
	if doc.Files[0].Hash != oldHash {
		t.Error("a failed replace changed the local tree")
	}
	for _, w := range writes {
		if w == "root" {
			t.Error("a failed replace wrote the root")
		}
	}
}
