package shipped

import "embed"

// Copies of factory/templates/github and factory/defaults/dod, written by
// scripts/export_shipped.py.
//
//go:embed files
var files embed.FS

// Template is a workflow template, such as `factory.yml`.
func Template(name string) (string, bool) { return read("files/workflows/" + name) }

// DodDefault is the shipped definition-of-done file, such as `spec.md`.
func DodDefault(name string) (string, bool) { return read("files/dod/" + name) }

func read(path string) (string, bool) {
	raw, err := files.ReadFile(path)
	return string(raw), err == nil
}
