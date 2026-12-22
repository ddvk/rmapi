package sync15

import (
	"encoding/hex"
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
	if err := ctx.ReplaceDocumentFiles("id", []string{pdf, content}, "", false); err != nil {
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
	if err := ctx.ReplaceDocumentFiles("id", []string{pdf, content}, "", false); err == nil {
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

func TestReplaceDocumentFilesChecksBase(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	dir := t.TempDir()
	write := func(name, body string) (path, hash string) {
		path = filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		h, _, err := FileHashAndSize(path)
		if err != nil {
			t.Fatal(err)
		}
		return path, hex.EncodeToString(h)
	}
	base, baseHash := write("base.content", "{}")
	changed, changedHash := write("changed.content", `{"pageCount":2}`)
	next, _ := write("new.content", `{"pageCount":3}`)

	blobUrl, rootGet, rootPut := config.BlobUrl, config.RootGet, config.RootPut
	defer func() { config.BlobUrl, config.RootGet, config.RootPut = blobUrl, rootGet, rootPut }()

	for _, tc := range []struct {
		name             string
		start, afterRace string // .content in the cloud before the put, and at the first root write
		wantErr          bool
		wantRootWrites   int
	}{
		{"unchanged", baseHash, "", false, 1},
		{"changed before the put", changedHash, "", true, 0},
		{"changed during the put", baseHash, changedHash, true, 1},
		{"another document changed during the put", baseHash, baseHash, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newTree := func(contentHash string) *HashTree {
				doc := NewBlobDoc("doc", "id", model.DocumentType, "")
				if err := doc.AddFile(&Entry{DocumentID: "id.content", Hash: contentHash}); err != nil {
					t.Fatal(err)
				}
				tree := &HashTree{}
				if err := tree.Add(doc); err != nil {
					t.Fatal(err)
				}
				return tree
			}

			rootWrites := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/root" && r.Method == http.MethodPut {
					rootWrites++
					if tc.afterRace != "" && rootWrites == 1 {
						w.WriteHeader(http.StatusPreconditionFailed)
						return
					}
					var req model.BlobRootStorageRequest
					json.NewDecoder(r.Body).Decode(&req)
					json.NewEncoder(w).Encode(model.BlobRootStorageResponse{Hash: req.Hash, Generation: req.Generation + 1})
					return
				}
				if r.Method != http.MethodGet {
					return
				}
				remote := newTree(tc.afterRace)
				switch hash := strings.TrimPrefix(r.URL.Path, "/files/"); hash {
				case "/root":
					json.NewEncoder(w).Encode(model.BlobRootStorageResponse{Hash: remote.Hash, Generation: 5})
				case remote.Hash:
					index, _ := remote.IndexReader()
					io.Copy(w, index)
				case remote.Docs[0].Hash:
					index, _ := remote.Docs[0].IndexReader()
					io.Copy(w, index)
				case baseHash:
					http.ServeFile(w, r, base)
				case changedHash:
					http.ServeFile(w, r, changed)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			config.BlobUrl, config.RootGet, config.RootPut = srv.URL+"/files/", srv.URL+"/root", srv.URL+"/root"

			client := transport.CreateHttpClientCtx(model.AuthTokens{})
			ctx := &ApiCtx{blobStorage: NewBlobStorage(&client), hashTree: newTree(tc.start)}
			err := ctx.ReplaceDocumentFiles("id", []string{next}, base, false)
			if tc.wantErr != (err != nil && strings.Contains(err.Error(), "page list has changed")) || (!tc.wantErr && err != nil) {
				t.Errorf("err = %v, want a page list error: %v", err, tc.wantErr)
			}
			if rootWrites != tc.wantRootWrites {
				t.Errorf("root writes = %d, want %d", rootWrites, tc.wantRootWrites)
			}
		})
	}
}
