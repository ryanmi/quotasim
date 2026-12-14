// Package schema embeds the JSON Schemas used to validate quotasim catalog
// and workload YAML documents.
package schema

import (
	"embed"
	"io/fs"
)

//go:embed *.json
var files embed.FS

// FS returns the embedded filesystem containing the schema JSON files.
func FS() fs.FS {
	return files
}

// Read returns the contents of an embedded schema file, for example
// "plans.schema.json".
func Read(name string) ([]byte, error) {
	return files.ReadFile(name)
}

// Names returns the sorted names of all embedded schema files.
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
