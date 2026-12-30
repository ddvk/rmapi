package shell

import (
	"bytes"
	"errors"
	"testing"

	"github.com/abiosoft/ishell"
	"github.com/juruen/rmapi/api"
	"github.com/juruen/rmapi/filetree"
	"github.com/juruen/rmapi/model"
	"github.com/stretchr/testify/assert"
)

// fakeRmApi records deletions; calling any method it doesn't define panics.
type fakeRmApi struct {
	api.ApiCtx
	tree    filetree.FileTreeCtx
	deleted []string
	synced  int
}

func (f *fakeRmApi) Filetree() *filetree.FileTreeCtx { return &f.tree }

func (f *fakeRmApi) SyncComplete() error {
	f.synced++
	return nil
}

// DeleteEntry refuses non-empty directories like the real one does.
func (f *fakeRmApi) DeleteEntry(node *model.Node, recursive, notify bool) error {
	if node.IsDirectory() && len(node.Children) > 0 && !recursive {
		return errors.New("directory is not empty")
	}
	f.deleted = append(f.deleted, node.Id())
	return nil
}

func newFakeRmApi() *fakeRmApi {
	f := &fakeRmApi{tree: filetree.CreateFileTreeCtx()}
	for _, d := range []model.Document{
		{ID: "id-dir", Name: "dir", Type: "CollectionType"},
		{ID: "id-empty", Name: "empty", Type: "CollectionType"},
		{ID: "id-a1", Parent: "id-dir", Name: "same", Type: "DocumentType"},
		{ID: "id-a2", Parent: "id-dir", Name: "same", Type: "DocumentType"},
		{ID: "id-b", Parent: "id-dir", Name: "other", Type: "DocumentType"},
	} {
		doc := d
		f.tree.AddDocument(&doc)
	}
	return f
}

func runRm(f *fakeRmApi, args ...string) (string, error) {
	var out bytes.Buffer
	sh := ishell.New()
	sh.SetOut(&out)
	sh.AddCmd(rmCmd(&ShellCtxt{node: f.tree.Root(), api: f}))
	err := sh.Process(append([]string{"rm"}, args...)...)
	return out.String(), err
}

func TestRmByIdDeletesOnlyThatEntry(t *testing.T) {
	f := newFakeRmApi()

	out, err := runRm(f, "--id", "id-a1")

	assert.NoError(t, err)
	assert.Equal(t, []string{"id-a1"}, f.deleted)
	assert.Equal(t, 1, f.synced)
	assert.Contains(t, out, "same")
	assert.Nil(t, f.tree.NodeById("id-a1"))
	assert.NotNil(t, f.tree.NodeById("id-a2"))

	// the ID is gone, so deleting it again fails
	_, err = runRm(f, "--id", "id-a1")
	assert.EqualError(t, err, "entry with ID 'id-a1' doesn't exist")
	assert.Equal(t, []string{"id-a1"}, f.deleted)
}

func TestRmByIdMultiple(t *testing.T) {
	f := newFakeRmApi()

	_, err := runRm(f, "--id", "id-a2", "id-b")

	assert.NoError(t, err)
	assert.Equal(t, []string{"id-a2", "id-b"}, f.deleted)
}

func TestRmByIdNeedsExactId(t *testing.T) {
	// "" is the root's ID and "trash" the trash's; the rest are not IDs at all
	for _, id := range []string{"", "trash", "id-a", "id-*", "ID-A1", "*", "/", "/dir/same", "dir"} {
		f := newFakeRmApi()

		// the valid ID comes first, and must not be deleted either
		out, err := runRm(f, "-r", "--id", "id-b", id)

		assert.EqualError(t, err, "entry with ID '"+id+"' doesn't exist")
		assert.Empty(t, f.deleted, "id %q", id)
		assert.Empty(t, out, "id %q", id)
	}
}

func TestRmByIdMissingParam(t *testing.T) {
	f := newFakeRmApi()

	_, err := runRm(f, "--id")

	assert.EqualError(t, err, "missing param")
	assert.Empty(t, f.deleted)
}

func TestRmByIdDirectories(t *testing.T) {
	f := newFakeRmApi()

	_, err := runRm(f, "--id", "id-dir")
	assert.EqualError(t, err, "failed to delete entry, directory is not empty")
	assert.Empty(t, f.deleted)

	_, err = runRm(f, "--id", "id-empty")
	assert.NoError(t, err)

	_, err = runRm(f, "-r", "--id", "id-dir")
	assert.NoError(t, err)
	assert.Equal(t, []string{"id-empty", "id-dir"}, f.deleted)
}

func TestRmByPath(t *testing.T) {
	// every entry with the name is deleted
	f := newFakeRmApi()
	_, err := runRm(f, "/dir/same")
	assert.NoError(t, err)
	assert.ElementsMatch(t, []string{"id-a1", "id-a2"}, f.deleted)

	// patterns work
	f = newFakeRmApi()
	_, err = runRm(f, "/dir/o*")
	assert.NoError(t, err)
	assert.Equal(t, []string{"id-b"}, f.deleted)

	// an ID is not a path
	f = newFakeRmApi()
	_, err = runRm(f, "/dir/id-a1")
	assert.Error(t, err)
	assert.Empty(t, f.deleted)

	// entries before a missing one are still deleted
	f = newFakeRmApi()
	_, err = runRm(f, "/dir/other", "/dir/missing")
	assert.Error(t, err)
	assert.Equal(t, []string{"id-b"}, f.deleted)
}
