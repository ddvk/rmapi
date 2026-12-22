package sync15

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/juruen/rmapi/config"
	"github.com/juruen/rmapi/model"
	"github.com/juruen/rmapi/transport"
)

func TestSyncFailsWhenRootWriteNeverLands(t *testing.T) {
	// Sync saves the tree to the user's cache folder.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	rootWrites := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/root" && r.Method == http.MethodPut:
			rootWrites++
			w.WriteHeader(http.StatusPreconditionFailed)
		case r.URL.Path == "/root":
			w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	blobUrl, rootGet, rootPut := config.BlobUrl, config.RootGet, config.RootPut
	defer func() { config.BlobUrl, config.RootGet, config.RootPut = blobUrl, rootGet, rootPut }()
	config.BlobUrl, config.RootGet, config.RootPut = srv.URL+"/files/", srv.URL+"/root", srv.URL+"/root"

	client := transport.CreateHttpClientCtx(model.AuthTokens{})
	err := Sync(NewBlobStorage(&client), &HashTree{}, func(*HashTree) error { return nil }, false)
	if err == nil {
		t.Fatal("expected an error when every root write is rejected")
	}
	if rootWrites != 10 {
		t.Errorf("expected 10 root writes, got %d", rootWrites)
	}
}

func TestSyncAfterRootWriteReplyWasLost(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	tree := &HashTree{Generation: 1}
	if err := tree.Rehash(); err != nil {
		t.Fatal(err)
	}

	// The cloud already has this root, one generation ahead of the local tree.
	remote := model.BlobRootStorageResponse{Hash: tree.Hash, Generation: 2}
	rootWrites := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/root" {
			return
		}
		if r.Method == http.MethodPut {
			rootWrites++
			var req model.BlobRootStorageRequest
			json.NewDecoder(r.Body).Decode(&req)
			if req.Generation != remote.Generation {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			remote.Generation++
		}
		json.NewEncoder(w).Encode(remote)
	}))
	defer srv.Close()

	blobUrl, rootGet, rootPut := config.BlobUrl, config.RootGet, config.RootPut
	defer func() { config.BlobUrl, config.RootGet, config.RootPut = blobUrl, rootGet, rootPut }()
	config.BlobUrl, config.RootGet, config.RootPut = srv.URL+"/files/", srv.URL+"/root", srv.URL+"/root"

	client := transport.CreateHttpClientCtx(model.AuthTokens{})
	if err := Sync(NewBlobStorage(&client), tree, func(*HashTree) error { return nil }, false); err != nil {
		t.Fatal(err)
	}
	if rootWrites != 2 {
		t.Errorf("expected 2 root writes, got %d", rootWrites)
	}
}
