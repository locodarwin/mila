// Package collabora is Mila's side of editing Word and Excel files in
// Collabora Online over WOPI: which files it covers, Collabora's discovery
// (where its editor for each kind of file is), the access tokens Collabora
// carries back to Mila, and the bookkeeping that keeps autosaves from
// piling up as versions. The routes themselves are in httpapi/collabora.go.
package collabora

import (
	"path"
	"slices"
	"strings"
)

// Extensions are the kinds of file Mila offers to edit in Collabora: Word,
// Excel and their OpenDocument cousins.
var Extensions = []string{"docx", "doc", "odt", "xlsx", "xls", "ods"}

// ExtensionOf is a file name's extension in lower case, without the dot.
func ExtensionOf(name string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
}

// Covers says whether a file of this name is one Mila edits in Collabora.
func Covers(name string) bool {
	return slices.Contains(Extensions, ExtensionOf(name))
}
