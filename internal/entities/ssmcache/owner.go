// Package ssmcache binds shared cache operations to the Panel storage root.
package ssmcache

import (
	"path/filepath"

	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	shared "github.com/AviaryDevs/solovey-runtime/core/ssmcache"
	"github.com/AviaryDevs/solovey-ui/config/storage"
)

type Store = shared.Store

func Root() string {
	name, err := filepath.Abs(filepath.Join(storage.GetDBFolderPath(), "ssm"))
	if err != nil {
		return ""
	}
	return name
}

func Path(raw []byte) (string, error) { return shared.Path(raw) }
func New(name string) (*Store, error) { return shared.New(Root(), name) }
func NamespaceKey(name string) string { return shared.NamespaceKey(Root(), name) }
func OptionsFindings(path string, raw []byte) []diagnostics.Finding {
	return shared.OptionsFindings(Root(), path, raw)
}
func ConfigFindings(raw []byte) []diagnostics.Finding { return shared.ConfigFindings(Root(), raw) }
