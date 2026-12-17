//go:build !minimal

package telegram

import (
	"net/http"

	"github.com/AviaryDevs/solovey-backend/security/ssrf"
	"github.com/AviaryDevs/solovey-platform/network/proxyhttp"
)

type ProxyConfig = proxyhttp.Config

// NewHTTPClient binds the shared transport to the Panel's existing proxy policy.
func NewHTTPClient(cfg ProxyConfig) (*http.Client, error) {
	return proxyhttp.NewHTTPClient(cfg, ValidateProxyURL)
}

func ValidateProxyURL(rawURL string) error {
	return ssrf.ValidateProxyURL(rawURL)
}
