// Command gofastmsbin extracts Word, Excel and PowerPoint files in the
// binary formats of Office 97 to 2003 (.doc, .xls, .ppt) into the
// shared document model of the go-fast libraries and prints them as JSON,
// Markdown or plain text.
//
//	gofastmsbin [flags] file-or-directory...
//
// A directory stands for the Office files in it and below it. With one
// input the JSON is indented; with several, or with -children=separate,
// each document is one line.
// JSON, Markdown and text are written as the parts are read, a block and
// a row at a time, so that what is held is about the parts being read (a
// sheet, a slide, a Word document's body) and never the document
// encoded; the bytes are those of the document read whole. With
// -children=separate a document is read whole, and written with each
// embedded object after it. Should reading stop partway through a file
// (an interrupt), what was written of it is cut short and the command
// says so. Only the documents go to standard output: everything said
// about them goes to standard error, and the exit status is 1 if any
// input could not be read.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-msbin"
	"github.com/go-fast-docs/go-fast-ooxml"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

// The extensions of the files this command picks out of a directory.
var extensions = map[string]bool{
	".doc": true, ".dot": true,
	".xls": true, ".xlt": true, ".xla": true,
	".ppt": true, ".pps": true, ".pot": true,
}

// run is the command: it reads args and writes documents to stdout and
// messages to stderr, and returns the exit status.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gofastmsbin", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var (
		format   = flags.String("format", "json", "what to print: json, markdown or text")
		output   = flags.String("o", "", "write to this file instead of standard output")
		parts    = flags.String("parts", "", "parts to read, by number: 3, or 2-5 (the body of a Word document is part 1; sheets and slides count from 1)")
		images   = flags.String("images", "meta", "pictures: meta (a block for each, with its place, size and alternative text), data (their bytes too) or none")
		cells    = flags.Bool("cells", false, "report what the cells of a workbook hold besides what they show: formulas, types and stored values")
		spans    = flags.Bool("spans", false, "report bold, italic and the like, and links, as spans")
		workers  = flags.Int("workers", 0, "sheets or slides read at a time (0: one for each CPU)")
		password = flags.String("password", "", "password of an encrypted file, and of encrypted files embedded in it")
		maxCells = flags.Int64("max-cells", 0, "cells kept from a workbook (0: the default, 20 million; -1: no limit)")
		maxBytes = flags.Int64("max-decoded-bytes", 0, "bytes a file and the files embedded in it may be expanded to: macro code, compressed pictures, embedded files written out (0: the default, 2 GiB; -1: no limit)")
		maxText  = flags.Int64("max-text-bytes", 0, "bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB; -1: no limit)")
		quiet    = flags.Bool("quiet", false, "say nothing about files that were read; failures are still reported")
		version  = flags.Bool("version", false, "print the version and exit")
	)
	// The render flags shared by every go-fast command, defined by core.
	renderFlags := gofastcore.AddRenderFlags(flags)
	unused := gofastcore.AddUnusedMastersFlag(flags)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: gofastmsbin [flags] file-or-directory...")
		fmt.Fprintln(stderr, "Extracts Word, Excel and PowerPoint files in the binary formats (.doc, .xls, .ppt). A directory stands for such files in it and below it.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "gofastmsbin", moduleVersion())
		return 0
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "gofastmsbin: "+format+"\n", args...)
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	if *format != "json" && *format != "markdown" && *format != "text" {
		return fail("unknown format %q: json, markdown or text", *format)
	}
	opts := gofastcore.Options{Workers: *workers, Spans: *spans, Cells: *cells, Password: *password}
	opts.UnusedMasters = *unused
	opts.Limits.MaxDecodedBytes, opts.Limits.MaxTextBytes = *maxBytes, *maxText
	switch *images {
	case "none":
		opts.Images = gofastcore.ImagesNone
	case "meta":
		opts.Images = gofastcore.ImagesMeta
	case "data":
		opts.Images = gofastcore.ImagesData
	default:
		return fail("unknown value %q for -images: none, meta or data", *images)
	}
	if *parts != "" {
		first, last, ok := strings.Cut(*parts, "-")
		if !ok {
			last = first
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(first))
		b, err2 := strconv.Atoi(strings.TrimSpace(last))
		if err1 != nil || err2 != nil || a < 1 || b < a {
			return fail("-parts wants a number or a range such as 2-5, not %q", *parts)
		}
		opts.Parts = gofastcore.PartRange{First: a, Last: b}
	}
	extractor := &gofastmsbin.Extractor{MaxCells: *maxCells}
	opts.Child = gofastcore.PointToGofast(children(extractor))

	// The inputs: the files named, and the Office files in the
	// directories named.
	var inputs []string
	status := 0
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		if err != nil {
			fmt.Fprintf(stderr, "gofastmsbin: %v\n", err)
			status = 1
			continue
		}
		if !info.IsDir() {
			inputs = append(inputs, arg)
			continue
		}
		var found []string
		err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(stderr, "gofastmsbin: %v\n", err)
				status = 1
				return nil
			}
			// Office keeps a lock file named "~$..." beside an open file.
			if !d.IsDir() && extensions[strings.ToLower(filepath.Ext(path))] && !strings.HasPrefix(d.Name(), "~$") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "gofastmsbin: %v\n", err)
			status = 1
		}
		sort.Strings(found)
		inputs = append(inputs, found...)
	}

	out := stdout
	if *output != "" {
		file, err := os.Create(*output)
		if err != nil {
			fmt.Fprintf(stderr, "gofastmsbin: %v\n", err)
			return 1
		}
		defer file.Close()
		out = file
	}
	w := bufio.NewWriter(out)
	defer w.Flush()
	render := &gofastcore.RenderOptions{}
	renderFlags.Apply(render)
	var jsonOpts *gofastcore.JSONOptions
	if len(inputs) == 1 {
		jsonOpts = &gofastcore.JSONOptions{Indent: "  "}
	}
	// open gives the writer of a document in the format asked for.
	open := func(head *gofastcore.Document) gofastcore.PartWriter {
		switch *format {
		case "markdown":
			return gofastcore.NewMarkdownRenderer(w, head, render)
		case "text":
			return gofastcore.NewTextRenderer(w, head, render)
		}
		return gofastcore.NewJSONWriter(w, head, jsonOpts)
	}

	written := 0
	for _, path := range inputs {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "gofastmsbin: interrupted")
			return 1
		}
		o := opts
		o.Name = filepath.Base(path)
		if !renderFlags.Separate() {
			// Written a part at a time, as the parts are read. Markdown
			// and text of several files begin with the file's name, once
			// its first part has been read.
			begin := func() {
				if len(inputs) == 1 || *format == "json" {
					return
				}
				if written > 0 {
					fmt.Fprintln(w)
				}
				if *format == "markdown" {
					fmt.Fprintf(w, "<!-- %s -->\n\n", strings.ReplaceAll(path, "--", "- -"))
				} else {
					fmt.Fprintf(w, "==> %s <==\n", path)
				}
			}
			warnings, started, err := streamFile(ctx, extractor, path, &o, w, open, begin)
			if err == nil && *format != "json" {
				_, err = fmt.Fprintln(w)
			}
			if err != nil {
				if started {
					// What was written of the document is cut short.
					w.Flush()
					fmt.Fprintf(stderr, "%s: %v; the output for it is cut short\n", path, err)
					return 1
				}
				fmt.Fprintf(stderr, "%s: %v\n", path, err)
				status = 1
				continue
			}
			if !*quiet {
				if note := gofastcore.Remarks(warnings); note != "" {
					fmt.Fprintf(stderr, "%s: %s\n", path, note)
				}
			}
			if err := w.Flush(); err != nil {
				fmt.Fprintf(stderr, "gofastmsbin: writing %s: %v\n", path, err)
				return 1
			}
			written++
			continue
		}
		doc, err := extractor.ExtractFile(ctx, path, &o)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			status = 1
			continue
		}
		if !*quiet {
			if note := doc.Remarks(); note != "" {
				fmt.Fprintf(stderr, "%s: %s\n", path, note)
			}
		}
		// With -children=separate, each embedded object is a document of
		// its own after its file, traced to where it stands; the document
		// is read whole, and JSON written a document a line.
		docs := doc.Separate()
		for i, d := range docs {
			if err != nil {
				break
			}
			switch *format {
			case "json":
				var buf []byte
				if buf, err = d.AppendJSON(nil, nil); err == nil {
					_, err = w.Write(append(buf, '\n'))
				}
			case "markdown":
				if len(inputs) > 1 && i == 0 {
					if written > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "<!-- %s -->\n\n", strings.ReplaceAll(path, "--", "- -"))
				}
				if i > 0 {
					fmt.Fprintln(w)
				}
				if err = d.WriteMarkdown(w, render); err == nil {
					_, err = fmt.Fprintln(w)
				}
			default:
				if len(inputs) > 1 && i == 0 {
					if written > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "==> %s <==\n", path)
				}
				if i > 0 {
					fmt.Fprintln(w)
				}
				if err = d.WriteText(w, render); err == nil {
					_, err = fmt.Fprintln(w)
				}
			}
		}
		if err == nil {
			err = w.Flush()
		}
		if err != nil {
			fmt.Fprintf(stderr, "gofastmsbin: writing %s: %v\n", path, err)
			return 1
		}
		written++
	}
	return status
}

// streamFile opens the file at path and writes the document it holds a
// part at a time, as each is read, with the PartWriter open gives for its
// fields before the parts, so that what is held is about one part and not
// the whole document. begin is called before the first part is written,
// or before the end of a document with no part: an error before then
// leaves the output as it was. Each part is flushed to out as it is done.
//
// It returns the document's warnings, its own and its parts', for the
// remarks on standard error. written says whether any of the document has
// been written: an error after that leaves the output cut short.
func streamFile(ctx context.Context, e *gofastmsbin.Extractor, path string, o *gofastcore.Options, out *bufio.Writer,
	open func(head *gofastcore.Document) gofastcore.PartWriter, begin func()) (warnings []gofastcore.Warning, written bool, err error) {
	f, err := e.Open(path, o)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	pw := open(&gofastcore.Document{SchemaVersion: gofastcore.SchemaVersion, Source: f.Source(), Metadata: f.Metadata()})
	for part, err := range f.Parts(ctx) {
		if err != nil {
			return warnings, written, err
		}
		warnings = append(warnings, part.Warnings...)
		if !written {
			begin()
			written = true
		}
		if err := pw.WritePart(&part); err != nil {
			return warnings, written, err
		}
		if err := out.Flush(); err != nil {
			return warnings, written, err
		}
	}
	if !written {
		begin()
		written = true
	}
	// The children and the warnings are complete once the parts have been
	// read; Children adds to what Warnings says.
	children, err := f.Children(ctx)
	if err != nil {
		return warnings, written, err
	}
	own := f.Warnings()
	warnings = append(warnings, own...)
	if err := pw.WriteChildren(children); err != nil {
		return warnings, written, err
	}
	if err := pw.WriteWarnings(own); err != nil {
		return warnings, written, err
	}
	return warnings, written, pw.Close()
}

// moduleVersion is the version this command was built from.
func moduleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// children reads the files embedded in a document: one of the binary
// Office formats with this library, an Office Open XML file (.docx,
// .xlsx, .pptx) with go-fast-ooxml. Which it is is decided from the
// file's first bytes, never from its name. Anything else is listed and
// not read: the command gofast of github.com/go-fast-docs/go-fast reads
// documents with files of other formats in them.
func children(extractor *gofastmsbin.Extractor) gofastcore.ChildFunc {
	open := &gofastooxml.Extractor{}
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		var head [8]byte
		n, _ := r.ReadAt(head[:], 0)
		switch {
		case n >= 4 && string(head[:4]) == "PK\x03\x04":
			return open.Extract(ctx, r, size, o)
		case n == 8 && string(head[:]) == "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1":
			// A compound file: one of these formats, or an encrypted
			// Office Open XML package, which is a compound file too.
			doc, err := extractor.Extract(ctx, r, size, o)
			if errors.Is(err, gofastcore.ErrUnsupported) {
				if other, err2 := open.Extract(ctx, r, size, o); err2 == nil || !errors.Is(err2, gofastcore.ErrUnsupported) {
					return other, err2
				}
			}
			return doc, err
		}
		return nil, fmt.Errorf("gofastmsbin: an embedded file that is neither a binary Office file nor an Office Open XML file: %w", gofastcore.ErrUnsupported)
	}
}
