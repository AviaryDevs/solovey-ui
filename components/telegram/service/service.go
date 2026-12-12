//go:build !minimal

// Package telegram sends Telegram notifications and backups using injected
// settings and runtime capabilities. It never imports the parent service package.
package telegram

import (
	"context"
	"net/http"

	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	canonical "github.com/AviaryDevs/solovey-component-telegram/service"
)

type Settings interface {
	GetTelegramEnabled() (bool, error)
	GetTelegramBotToken(context.Context) (string, error)
	GetTelegramChatID() (string, error)
	canonical.TransportSettings
}

type BackupSettings interface {
	Settings
	GetTelegramBackupEnabled() (bool, error)
	HasTelegramBackupPassphrase() (bool, error)
	GetTelegramBackupExcludeTables() (string, error)
	GetTelegramBackupMaxSizeMB() (int, error)
	GetTelegramBackupPassphraseBytes() ([]byte, error)
}

type AuditRecord = canonical.AuditRecord

type RuntimeProvider = canonical.RuntimeProvider

type Service struct {
	Settings Settings
	Runtime  RuntimeProvider
	Notifier *Notifier
	Client   *http.Client
}

type Result = canonical.Result

func (s *Service) feature() *canonical.Service {
	if s == nil {
		return nil
	}
	return &canonical.Service{Settings: s.Settings, Operations: dbsqlite.AcquireOperation, ResolveClient: s.httpClient, Notifier: s.Notifier, Client: s.Client}
}
