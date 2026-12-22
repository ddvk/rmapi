package sync15

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juruen/rmapi/config"
	"github.com/juruen/rmapi/model"
	"github.com/juruen/rmapi/transport"
)

func TestFailedSyncIsNotPublishedByTheNextOne(t *testing.T) {
	// Sync saves the tree to the user's cache folder.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	failIndex := true
	blobs := map[string]string{}
	var root string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/root" {
			var req model.BlobRootStorageRequest
			json.Unmarshal(body, &req)
			root = req.Hash
			json.NewEncoder(w).Encode(model.BlobRootStorageResponse{Hash: req.Hash, Generation: req.Generation + 1})
			return
		}
		if failIndex && r.Header.Get(transport.RmFileNameHeader) == "id.docSchema" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		blobs[strings.TrimPrefix(r.URL.Path, "/files/")] = string(body)
	}))
	defer srv.Close()

	blobUrl, rootPut := config.BlobUrl, config.RootPut
	defer func() { config.BlobUrl, config.RootPut = blobUrl, rootPut }()
	config.BlobUrl, config.RootPut = srv.URL+"/files/", srv.URL+"/root"

	pdf := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(pdf, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	doc := NewBlobDoc("doc", "id", model.DocumentType, "")
	oldHash := strings.Repeat("ab", 32)
	if err := doc.AddFile(&Entry{DocumentID: "id.pdf", Hash: oldHash}); err != nil {
		t.Fatal(err)
	}
	oldDocHash := doc.Hash
	client := transport.CreateHttpClientCtx(model.AuthTokens{})
	ctx := &ApiCtx{blobStorage: NewBlobStorage(&client), hashTree: &HashTree{Docs: []*BlobDoc{doc}}}

	if err := ctx.ReplaceDocumentFile("id", pdf, false); err == nil {
		t.Fatal("expected the failed index upload to be reported")
	}
	if _, err := ctx.CreateDir("", "dir", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(blobs[root], oldDocHash+":") {
		t.Errorf("the published root should still have the old document index %s, got:\n%s", oldDocHash, blobs[root])
	}

	// The same operation still works once uploads do.
	failIndex = false
	if err := ctx.ReplaceDocumentFile("id", pdf, false); err != nil {
		t.Fatal(err)
	}
	replaced, err := ctx.hashTree.FindDoc("id")
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Files[0].Hash == oldHash || blobs[replaced.Hash] == "" || !strings.Contains(blobs[root], replaced.Hash+":") {
		t.Error("the retried replace was not published")
	}
}
