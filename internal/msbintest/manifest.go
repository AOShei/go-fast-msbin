package msbintest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Entry is one file of the corpus, as testdata/corpus-dev.json or
// testdata/corpus-heldout.json lists it.
type Entry struct {
	Name    string `json:"name"`
	Format  string `json:"format"`
	Set     string `json:"set"`  // dev or heldout
	Path    string `json:"path"` // below testdata, in its set's tree: corpus/dev/<name> or corpus/heldout/<name>
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Licence string `json:"licence"`
}

// HeldOut reports whether the file is one of those that are only scored:
// a test may count what the library makes of it, and nobody looks at the
// file or at its output to see why.
func (e Entry) HeldOut() bool { return e.Set != "dev" }

// Manifests are the files of the manifest, one per set, so that reading
// the development files' entries never shows a held-out file's name.
var Manifests = []string{"corpus-dev.json", "corpus-heldout.json"}

// Corpus reads the manifests in the given testdata directory and returns
// the entries whose files are present, in the order of their names, with
// Path made a path that can be opened. It returns nothing where the
// corpus was not downloaded.
func Corpus(testdata string) ([]Entry, error) {
	var all []Entry
	for _, name := range Manifests {
		raw, err := os.ReadFile(filepath.Join(testdata, name))
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var set []Entry
		if err := json.Unmarshal(raw, &set); err != nil {
			return nil, err
		}
		all = append(all, set...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	var present []Entry
	for _, e := range all {
		e.Path = filepath.Join(testdata, filepath.FromSlash(e.Path))
		if info, err := os.Stat(e.Path); err == nil && info.Size() == e.Size {
			present = append(present, e)
		}
	}
	return present, nil
}
