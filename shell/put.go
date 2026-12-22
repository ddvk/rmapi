package shell

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/abiosoft/ishell"
	"github.com/juruen/rmapi/util"
	"github.com/ogier/pflag"
	pdf "github.com/unidoc/unipdf/v3/model"
)

func putCmd(ctx *ShellCtxt) *ishell.Cmd {
	longHelp := `Usage: put [options] <local_file> [remote_directory]`

	return &ishell.Cmd{
		Name:      "put",
		Help:      "copy a local document to cloud",
		Completer: createFsEntryCompleter(),
		LongHelp:  longHelp,
		Func: func(c *ishell.Context) {
			if len(c.Args) == 0 {
				c.Err(errors.New("missing source file"))
				return
			}

			// Parse flags using pflag
			flags := pflag.NewFlagSet("put", pflag.ContinueOnError)

			force := flags.Bool("force", false, "Overwrite existing file (recreates document)")
			contentOnly := flags.Bool("content-only", false, "Overwrite existing file (recreates document)")
			pageList := flags.String("page-list", "", "with --content-only: a .content file to replace the document's page list with, in the same sync as the PDF")
			pageListBase := flags.String("page-list-base", "", "with --page-list: the .content file the new one was made from; fails if the document's page list has changed since")
			coverpage := flags.String("coverpage", "", "Set coverpage (0 to disable, 1 to set first page as cover)")
			currentpageStr := flags.String("currentpage", "", "Set current page (1-indexed)")
			contrast := flags.String("contrast", "", "Set contrast filter (fullpage, off, adaptive)")

			if !processFlagSet(flags, longHelp, c.Args, c) {
				return
			}

			args := flags.Args()
			if len(args) == 0 {
				c.Err(errors.New("missing source file"))
				return
			}

			// Validate flags are mutually exclusive
			if *force && *contentOnly {
				c.Err(errors.New("--force and --content-only cannot be used together"))
				return
			}
			if *pageListBase != "" && *pageList == "" {
				c.Err(errors.New("--page-list-base can only be used with --page-list"))
				return
			}
			if *pageList != "" {
				if !*contentOnly {
					c.Err(errors.New("--page-list can only be used with --content-only"))
					return
				}
				// Files are matched by extension, so any other type would replace the wrong one.
				if _, ext := util.DocPathToName(*pageList); ext != "content" {
					c.Err(errors.New("--page-list must be a .content file"))
					return
				}
			}

			// Parse coverpage flag
			var coverpageFlag *int
			if *coverpage != "" {
				switch *coverpage {
				case "0":
					// Don't set coverpage (coverpageFlag remains nil)
				case "1":
					val := 0 // First page is 0 in the document metadata
					coverpageFlag = &val
				default:
					c.Err(errors.New("--coverpage value must be 0 or 1"))
					return
				}
			}

			_, srcExt := util.DocPathToName(args[0])

			var currentPageFlag *int
			var pageCountFlag *int
			if *currentpageStr != "" {
				if srcExt != "pdf" {
					c.Err(errors.New("--currentpage is only supported for PDF files"))
					return
				}
				val, err := strconv.Atoi(*currentpageStr)
				if err != nil || val < 1 {
					c.Err(errors.New("--currentpage must be a positive integer"))
					return
				}

				f, err := os.Open(args[0])
				if err != nil {
					c.Err(fmt.Errorf("failed to open file: %v", err))
					return
				}
				reader, err := pdf.NewPdfReader(f)
				f.Close()
				if err != nil {
					c.Err(fmt.Errorf("failed to read PDF: %v", err))
					return
				}
				numPages, err := reader.GetNumPages()
				if err != nil {
					c.Err(fmt.Errorf("failed to get page count: %v", err))
					return
				}
				if val > numPages {
					c.Err(fmt.Errorf("--currentpage %d exceeds page count (%d)", val, numPages))
					return
				}
				pageCountFlag = &numPages

				val-- // convert 1-indexed to 0-indexed
				currentPageFlag = &val
			}

			var contrastFlag *string
			if *contrast != "" {
				if srcExt != "pdf" && srcExt != "epub" {
					c.Err(errors.New("--contrast is only supported for PDF and epub files"))
					return
				}
				switch *contrast {
				case "fullpage", "off":
					contrastFlag = contrast
				case "adaptive":
					// leave nil to omit field
				default:
					c.Err(errors.New("--contrast must be fullpage, off, or adaptive"))
					return
				}
			}

			srcName := args[0]

			// Handle --content-only mode (replace PDF content)
			if *contentOnly {
				// Validate that source file is a PDF
				_, ext := util.DocPathToName(srcName)
				if ext != "pdf" {
					c.Err(errors.New("--content-only can only be used with PDF files"))
					return
				}

				docName, _ := util.DocPathToName(srcName)
				node := ctx.node
				var err error

				// Parse destination directory if provided
				if len(args) == 2 {
					node, err = ctx.api.Filetree().NodeByPath(args[1], ctx.node)
					if err != nil || node.IsFile() {
						c.Err(errors.New("directory doesn't exist"))
						return
					}
				}

				existingNode, err := ctx.api.Filetree().NodeByPath(docName, node)
				if err != nil {
					if *pageList != "" {
						c.Err(fmt.Errorf("--page-list needs an existing document, and [%s] was not found", docName))
						return
					}
					// Document doesn't exist, create new one
					c.Printf("uploading: [%s]...", srcName)
					dstDir := node.Id()
					document, err := ctx.api.UploadDocument(dstDir, srcName, true, coverpageFlag, currentPageFlag, pageCountFlag, contrastFlag)
					if err != nil {
						c.Err(fmt.Errorf("failed to upload file [%s]: %v", srcName, err))
						return
					}
					c.Println("OK")
					ctx.api.Filetree().AddDocument(document)
					return
				}

				if existingNode.IsDirectory() {
					c.Err(errors.New("cannot replace directory with file"))
					return
				}

				c.Printf("replacing PDF content of [%s] with [%s]...", docName, srcName)
				sources := []string{srcName}
				if *pageList != "" {
					// First, so a changed page list fails before the PDF uploads.
					sources = []string{*pageList, srcName}
				}
				if err := ctx.api.ReplaceDocumentFiles(existingNode.Document.ID, sources, *pageListBase, true); err != nil {
					c.Err(fmt.Errorf("failed to replace content: %v", err))
					return
				}
				c.Println("OK")
				return
			}

			// Handle regular upload or --force mode
			docName, _ := util.DocPathToName(srcName)
			node := ctx.node
			var err error

			// Parse destination directory if provided
			if len(args) == 2 {
				node, err = ctx.api.Filetree().NodeByPath(args[1], ctx.node)
				if err != nil || node.IsFile() {
					c.Err(errors.New("directory doesn't exist"))
					return
				}
			}

			// Check if file exists and handle --force
			existingNode, err := ctx.api.Filetree().NodeByPath(docName, node)
			if err == nil {
				// File exists
				if !*force {
					c.Err(errors.New("entry already exists (use --force to recreate, --content-only to replace content)"))
					return
				}
				// Use --force: completely replace document (delete old, upload new)
				if existingNode.IsDirectory() {
					c.Err(errors.New("cannot overwrite directory with file"))
					return
				}
				c.Printf("replacing: [%s]...", srcName)

				// Delete existing document
				if err := ctx.api.DeleteEntry(existingNode, false, false); err != nil {
					c.Err(fmt.Errorf("failed to delete existing file: %v", err))
					return
				}
				ctx.api.Filetree().DeleteNode(existingNode)

				// Upload new document
				dstDir := node.Id()
				document, err := ctx.api.UploadDocument(dstDir, srcName, true, coverpageFlag, currentPageFlag, pageCountFlag, contrastFlag)
				if err != nil {
					c.Err(fmt.Errorf("failed to upload replacement file [%s]: %v", srcName, err))
					return
				}

				c.Println("OK")
				ctx.api.Filetree().AddDocument(document)
				return
			}

			// File doesn't exist, upload new document
			c.Printf("uploading: [%s]...", srcName)
			dstDir := node.Id()
			document, err := ctx.api.UploadDocument(dstDir, srcName, true, coverpageFlag, currentPageFlag, pageCountFlag, contrastFlag)

			if err != nil {
				c.Err(fmt.Errorf("failed to upload file [%s] %v", srcName, err))
				return
			}

			c.Println("OK")

			ctx.api.Filetree().AddDocument(document)
		},
	}
}
