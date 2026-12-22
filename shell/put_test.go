package shell

import (
	"testing"

	"github.com/abiosoft/ishell"
	"github.com/juruen/rmapi/api"
	"github.com/juruen/rmapi/filetree"
	"github.com/juruen/rmapi/model"
	"github.com/stretchr/testify/assert"
)

// Any call other than these two panics on the nil interface.
type fakeApi struct {
	api.ApiCtx
	tree     filetree.FileTreeCtx
	replaced []string
	base     string
}

func (f *fakeApi) Filetree() *filetree.FileTreeCtx { return &f.tree }

func (f *fakeApi) ReplaceDocumentFiles(docId string, paths []string, base string, notify bool) error {
	f.replaced, f.base = paths, base
	return nil
}

func runPut(args ...string) (*fakeApi, error) {
	f := &fakeApi{tree: filetree.CreateFileTreeCtx()}
	f.tree.AddDocument(&model.Document{ID: "id", Name: "doc", Type: "DocumentType"})
	sh := ishell.New()
	sh.AddCmd(putCmd(&ShellCtxt{node: f.tree.Root(), api: f}))
	err := sh.Process(append([]string{"put"}, args...)...)
	return f, err
}

func TestPutPageList(t *testing.T) {
	f, err := runPut("--content-only", "--page-list=new.content", "--page-list-base=old.content", "doc.pdf")
	assert.NoError(t, err)
	assert.Equal(t, []string{"new.content", "doc.pdf"}, f.replaced)
	assert.Equal(t, "old.content", f.base)

	f, err = runPut("--content-only", "doc.pdf")
	assert.NoError(t, err)
	assert.Equal(t, []string{"doc.pdf"}, f.replaced)
	assert.Empty(t, f.base)

	for _, tc := range []struct {
		args []string
		err  string
	}{
		{[]string{"--page-list=new.content", "doc.pdf"}, "--content-only"},
		{[]string{"--content-only", "--page-list-base=old.content", "doc.pdf"}, "with --page-list"},
		{[]string{"--content-only", "--page-list=other.pdf", "doc.pdf"}, ".content file"},
		{[]string{"--content-only", "--page-list=new.content", "missing.pdf"}, "existing document"},
	} {
		f, err := runPut(tc.args...)
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), tc.err)
		}
		assert.Empty(t, f.replaced)
	}
}
