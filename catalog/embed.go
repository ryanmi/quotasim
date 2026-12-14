// Package catalog embeds the reviewed quotasim catalog snapshot YAML files.
package catalog

import (
	"embed"
	"io/fs"
)

//go:embed *.yaml
var files embed.FS

// FS returns the embedded filesystem containing the catalog YAML files.
func FS() fs.FS {
	return files
}

// Read returns the contents of an embedded catalog file, for example
// "plans.yaml".
func Read(name string) ([]byte, error) {
	return files.ReadFile(name)
}

// Names returns the sorted names of all embedded catalog files.
func Names() ([]string, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
