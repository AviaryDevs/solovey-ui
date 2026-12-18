package singboxconfig

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/AviaryDevs/solovey-backend/security/ssrf"
	"github.com/AviaryDevs/solovey-runtime/config/baseconfig"
	"github.com/AviaryDevs/solovey-runtime/config/rulesetassets"
	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
	"github.com/AviaryDevs/solovey-ui/util/common"
)

const (
	managedRuSmartRuleSetTag          = "preset-ru-direct-geosite"
	managedRuSmartRuleSetRelativePath = "rulesets/geosite-ru-smart/direct-ru.srs"
	managedRuSmartDatFilename         = "geosite.dat"
	managedRuSmartCategory            = "direct-ru"
	managedRuSmartSourceURL           = "https://github.com/wastrel-g/geosite-ru-smart/releases/latest/download/geosite.dat"
	managedRuSmartDownloadLimit       = 16 << 20
	managedRuSmartDownloadTimeout     = 45 * time.Second
	managedRuSmartRefreshInterval     = 24 * time.Hour
)

type geositeRuSmartDownloader func(ctx context.Context, sourceURL string) ([]byte, error)

var downloadGeositeRuSmart geositeRuSmartDownloader = downloadGeositeRuSmartHTTP

func managedRuSmartRuleSetPath() string {
	return configstorage.CachePath(filepath.FromSlash(managedRuSmartRuleSetRelativePath))
}

func managedRuSmartDatPath() string {
	return filepath.Join(filepath.Dir(managedRuSmartRuleSetPath()), managedRuSmartDatFilename)
}

func PrepareRuntimeAssets(data json.RawMessage) ([]byte, error) {
	asset := ManagedRuleSet()
	geosite := rulesetassets.GeositeAsset{
		RuntimePath: asset.RuntimePath, SourcePath: managedRuSmartDatPath(),
		Category: managedRuSmartCategory, RefreshInterval: managedRuSmartRefreshInterval,
		Download: func(ctx context.Context) ([]byte, error) {
			return downloadGeositeRuSmart(ctx, managedRuSmartSourceURL)
		},
	}
	return rulesetassets.Prepare(data, asset, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), managedRuSmartDownloadTimeout)
		defer cancel()
		if err := geosite.Ensure(ctx); err != nil {
			return common.NewError("prepare RU smart rule-set: ", err)
		}
		return nil
	})
}

// NormalizeBaseConfig applies the Panel storage-path policy while Runtime
// owns the shared validation and encoding of the base document.
func NormalizeBaseConfig(data json.RawMessage) (string, error) {
	return baseconfig.NormalizeBaseConfig(data, func(raw json.RawMessage) (json.RawMessage, error) {
		projected, _, err := NormalizeManagedRuleSetsForStorage(raw)
		return projected, err
	})
}

func NormalizeManagedRuleSetsForStorage(data json.RawMessage) (json.RawMessage, bool, error) {
	asset := ManagedRuleSet()
	return rulesetassets.Rewrite(data, asset, asset.StoredPath)
}

func downloadGeositeRuSmartHTTP(ctx context.Context, sourceURL string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/octet-stream")
	request.Header.Set("User-Agent", "solovey-ui-geosite-ru-smart/1")

	response, err := ssrf.NewHTTPClient(managedRuSmartDownloadTimeout, "https").Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, common.NewError("unexpected geosite-ru-smart status: ", response.Status)
	}
	if response.ContentLength > managedRuSmartDownloadLimit {
		return nil, common.NewError("geosite-ru-smart download is too large")
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, managedRuSmartDownloadLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > managedRuSmartDownloadLimit {
		return nil, common.NewError("geosite-ru-smart download is too large")
	}
	return body, nil
}
