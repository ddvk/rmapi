package shell

import (
	"errors"
	"fmt"

	"github.com/abiosoft/ishell"
	"github.com/juruen/rmapi/filetree"
	"github.com/juruen/rmapi/model"
	"github.com/ogier/pflag"
)

func rmCmd(ctx *ShellCtxt) *ishell.Cmd {
	longHelp := `Usage: rm [options] <path>...
       rm --id [options] <id>...`

	return &ishell.Cmd{
		Name:      "rm",
		Help:      "delete entry",
		Completer: createEntryCompleter(ctx),
		LongHelp:  longHelp,
		Func: func(c *ishell.Context) {
			flagSet := pflag.NewFlagSet("rm", pflag.ContinueOnError)
			recursive := flagSet.BoolP("recursive", "r", false, "remove non empty folders")
			byId := flagSet.Bool("id", false, "interpret arguments as exact entry IDs instead of paths")
			if !processFlagSet(flagSet, longHelp, c.Args, c) {
				return
			}
			argRest := flagSet.Args()
			if len(argRest) < 1 {
				c.Err(errors.New("missing param"))
				return
			}

			// Look up every ID first, so that a wrong one fails before anything is deleted
			var nodesById []*model.Node
			if *byId {
				for _, id := range argRest {
					node, err := entryById(ctx.api.Filetree(), id)
					if err != nil {
						c.Err(err)
						return
					}
					nodesById = append(nodesById, node)
				}
			}

			for i, target := range argRest {
				var nodes []*model.Node
				var err error

				if *byId {
					nodes = nodesById[i : i+1]
				} else {
					nodes, err = ctx.api.Filetree().NodesByPath(target, ctx.node, false)
				}

				if err != nil {
					c.Err(err)
					return
				}
				for _, node := range nodes {
					c.Println("deleting: ", node.Name())
					err = ctx.api.DeleteEntry(node, *recursive, true)

					if err != nil {
						c.Err(fmt.Errorf("failed to delete entry, %v", err))
						return
					}

					ctx.api.Filetree().DeleteNode(node)
				}
			}

			err := ctx.api.SyncComplete()
			if err != nil {
				c.Err(err)
			}
		},
	}
}

// entryById returns the entry with exactly the given ID. The root and the trash
// are not entries that can be deleted, although NodeById returns them.
func entryById(tree *filetree.FileTreeCtx, id string) (*model.Node, error) {
	node := tree.NodeById(id)
	if node == nil || node.IsRoot() || node.Id() == filetree.TrashID {
		return nil, fmt.Errorf("entry with ID '%s' doesn't exist", id)
	}
	return node, nil
}
