// Package embed finds the objects a file of the three formats embeds as
// storages of its compound file, and hands each on as a file of its own.
//
// A Word file keeps its objects in the storage ObjectPool, one storage
// each; a workbook keeps them at its root, in storages named MBD and
// eight digits, and its links to files in storages named LNK. What a
// storage holds, and the file in it, is go-fast-core's oleobject's to
// say (a file in a stream, a compound document written out, or an
// equation, which is counted and not handed on); this package finds the
// storages, keeps to the decode budget, and hands the files on.
package embed

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/cfb"
	"github.com/AOShei/go-fast-core/clean"
	"github.com/AOShei/go-fast-core/oleobject"
	"github.com/AOShei/go-fast-msbin/internal/warn"
)

// Object is an embedded object: a storage of the file.
type Object struct {
	// Path is the storage's path from the root.
	Path []string
	// Link says the object is a link to a file outside, by the flag of
	// its "\x01Ole" stream ([MS-OLEDS] 2.3.3) or, in a workbook, by its
	// storage's name.
	Link bool
}

// Find lists the embedded objects of a file, in the order of its
// directory, and counts those past the bound on their number.
func Find(f *cfb.File) (objects []Object, past int64) {
	add := func(path ...string) {
		if len(objects) == warn.MaxObjects {
			past++
			return
		}
		objects = append(objects, Object{Path: path, Link: oleobject.Inspect(f, "", path...).Link})
	}
	for _, name := range f.List() {
		if !f.IsStorage(name) {
			continue
		}
		switch {
		case name == "ObjectPool":
			for _, child := range f.List(name) {
				if f.IsStorage(name, child) {
					add(name, child)
				}
			}
		case isNumbered(name, "MBD"):
			add(name)
		case isNumbered(name, "LNK"):
			if len(objects) == warn.MaxObjects {
				past++
				continue
			}
			objects = append(objects, Object{Path: []string{name}, Link: true})
		}
	}
	return objects, past
}

// isNumbered reports whether name is the prefix and eight hexadecimal
// digits, as a workbook names the storages of its objects.
func isNumbered(name, prefix string) bool {
	if len(name) != len(prefix)+8 || !strings.HasPrefix(name, prefix) {
		return false
	}
	for _, c := range name[len(prefix):] {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Result is what Hand gives.
type Result struct {
	Children []*gofastcore.Document
	// Links counts the objects that are links to files outside.
	Links int
	// Equations counts the objects that are equations of Equation Editor
	// or MathType, which are not files to hand on: they are counted as
	// content that is not read.
	Equations int
	// Damaged names the objects that could not be read.
	Damaged []string
	// Deep counts the objects whose storages nest too deep to write out;
	// NamesCut, the packaged files whose names were cut to a label's
	// length.
	Deep, NamesCut int64
	// Limited says the decode budget ran out: the objects from there on
	// are listed and not read.
	Limited bool
}

// Hand hands the embedded objects to the caller's child extractor. With
// no child extractor, or with read false, each is listed without being
// read. What is handed on is taken from the decode budget in ctx.
func Hand(ctx context.Context, f *cfb.File, opts *gofastcore.Options, objects []Object, read bool) Result {
	var res Result
	decoded := gofastcore.DecodeBudgetFrom(ctx)
	for _, o := range objects {
		if o.Link {
			res.Links++
			continue
		}
		label := clean.Label(o.Path[len(o.Path)-1])
		obj := oleobject.Inspect(f, label, o.Path...)
		if obj.Kind == oleobject.Equation {
			res.Equations++ // counted, no child (Hands)
			continue
		}
		name, mime, size := obj.Name, obj.MIME, obj.Size
		if opts == nil || opts.Child == nil {
			// Listed, not read: there is nobody to read it.
			res.add(o, opts.ExtractChild(ctx, name, mime, nil, size))
			continue
		}
		if !read || res.Limited || ctx.Err() != nil {
			res.add(o, listed(name, mime, size))
			continue
		}
		left := int64(1) << 62
		if decoded != nil {
			left = decoded.Left()
		}
		name, data, cut, err := obj.Read(f, left)
		if cut {
			res.NamesCut++
		}
		switch {
		case err == nil:
		case errors.Is(err, cfb.ErrDeep):
			res.Deep++
			res.add(o, listed(name, mime, size))
			continue
		case errors.Is(err, cfb.ErrLimit):
			res.Limited = true
			res.add(o, listed(name, mime, size))
			continue
		default:
			// What was read before the damage, if anything, is handed on;
			// with nothing read, the object is listed, failed, so that
			// every object Hands has a child (its number is known before
			// it is read: ChildOf).
			res.Damaged = append(res.Damaged, label)
			if len(data) == 0 {
				d := gofastcore.New("")
				d.Source.Name, d.Source.MIME, d.Source.Size = name, mime, size
				d.Warn(gofastcore.SeverityError, gofastcore.WarnChildFailed, "its storage is damaged: nothing of it could be read")
				res.add(o, d)
				continue
			}
		}
		if !decoded.Take(int64(len(data))) {
			res.Limited = true
			res.add(o, listed(name, mime, size))
			continue
		}
		// data is the object's own: Read makes it (or writes the storage
		// out) for this call, and nothing writes into it again.
		res.add(o, opts.ExtractChild(ctx, name, mime, gofastcore.OwnedBytes(data), int64(len(data))))
	}
	return res
}

// listed is an embedded file that is named and not read, because a limit
// was reached before it. The child extractor is not called for it: there
// is nothing to give it.
func listed(name, mime string, size int64) *gofastcore.Document {
	doc := gofastcore.New("")
	doc.Source.Name, doc.Source.MIME, doc.Source.Size = name, mime, size
	doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnChildNotExtracted, "a limit was reached before this file could be read")
	return doc
}

// add adds a document handed on for obj, which stands in the compound file
// as its storage (Source.Origin's Loc.Path, its path as the file names
// it; the caller gives the part that embeds it, where it knows it).
func (res *Result) add(obj Object, d *gofastcore.Document) {
	if d != nil && d.Source.Origin == nil {
		if path := strings.Join(obj.Path, "/"); pathOK(path) {
			d.Source.Origin = &gofastcore.ChildPlace{Loc: gofastcore.Location{Path: path}}
		}
	}
	res.Children = append(res.Children, d)
}

// pathOK reports whether a storage's path can be given as a place: text
// with no control character (C0, DEL or C1), as go-fast-core's Validate
// requires of every string. A compound file's names may hold any.
func pathOK(path string) bool {
	return path != "" && utf8.ValidString(path) && strings.IndexFunc(path, unicode.IsControl) < 0
}

// Hands reports whether Hand gives obj a child: every object but a link
// to a file outside and an equation, which are counted.
func Hands(f *cfb.File, obj Object) bool {
	if obj.Link {
		return false
	}
	return oleobject.Inspect(f, clean.Label(obj.Path[len(obj.Path)-1]), obj.Path...).Kind != oleobject.Equation
}

// ChildOf returns the number, from 1, of the child Hand gives the object
// at path among objects, before they are handed; ok is false for one
// that gets none.
func ChildOf(f *cfb.File, objects []Object, path ...string) (n int, ok bool) {
	for _, o := range objects {
		if !Hands(f, o) {
			continue
		}
		n++
		if slices.Equal(o.Path, path) {
			return n, true
		}
	}
	return 0, false
}
