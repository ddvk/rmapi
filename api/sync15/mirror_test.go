package sync15

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/juruen/rmapi/model"
)

type fakeRemote struct {
	root  string
	blobs map[string]string
	fail  string // hash of the blob that cannot be downloaded
}

func (f *fakeRemote) GetRootIndex() (string, int64, error) { return f.root, 2, nil }

func (f *fakeRemote) GetReader(hash, filename string) (io.ReadCloser, error) {
	if hash == f.fail {
		return nil, errors.New("download failed")
	}
	return io.NopCloser(strings.NewReader(f.blobs[hash])), nil
}

func TestMirrorRetriesADocumentThatFailedToDownload(t *testing.T) {
	oldHash, newHash := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	newTree := func(metadataHash, name string) *HashTree {
		doc := NewBlobDoc(name, "id", model.DocumentType, "")
		if err := doc.AddFile(&Entry{DocumentID: "id.metadata", Hash: metadataHash}); err != nil {
			t.Fatal(err)
		}
		tree := &HashTree{Generation: 1}
		if err := tree.Add(doc); err != nil {
			t.Fatal(err)
		}
		return tree
	}
	read := func(r io.Reader, err error) string {
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		return string(b)
	}

	local, remote := newTree(oldHash, "old"), newTree(newHash, "new")
	storage := &fakeRemote{root: remote.Hash, blobs: map[string]string{
		remote.Hash:         read(remote.IndexReader()),
		remote.Docs[0].Hash: read(remote.Docs[0].IndexReader()),
		newHash:             `{"visibleName":"new"}`,
	}}

	for _, hash := range []string{remote.Docs[0].Hash, newHash} {
		storage.fail = hash
		if err := local.Mirror(storage, 1); err == nil {
			t.Fatal("expected the failed download to be reported")
		}
	}

	storage.fail = ""
	if err := local.Mirror(storage, 1); err != nil {
		t.Fatal(err)
	}
	doc := local.Docs[0]
	if doc.Files[0].Hash != newHash || doc.Metadata.DocName != "new" {
		t.Errorf("the document still has its old files: %+v, name %q", *doc.Files[0], doc.Metadata.DocName)
	}
}
