//go:build !minimal

package service

import (
	"path/filepath"

	feature "github.com/AviaryDevs/solovey-component-fallback-html/service"
	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
)

func storageRoot() string {
	return filepath.Join(configstorage.GetDBFolderPath(), "fallback-html")
}

func newFileContent() *feature.FileContent {
	return feature.NewFileContent(feature.FileStorage{
		StorageRoot:       storageRoot(),
		TemplateCacheRoot: configstorage.CachePath(filepath.Join("fallback-html", "templates")),
	})
}

func assetRoot(siteID uint) string { return newFileContent().AssetRoot(siteID) }

// RemoveStorage is called by the Panel's admitted component drop-data path.
func RemoveStorage() error { return newFileContent().RemoveStorage() }
