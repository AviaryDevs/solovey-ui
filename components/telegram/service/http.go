//go:build !minimal

package telegram

import (
	"errors"
	"net/http"

	canonical "github.com/AviaryDevs/solovey-component-telegram/service"
	integrationtelegram "github.com/AviaryDevs/solovey-ui/componentkit/telegram"
)

var transport = canonical.NewClientResolver(func(url, username, password string) (*http.Client, error) {
	return integrationtelegram.NewHTTPClient(integrationtelegram.ProxyConfig{URL: url, Username: username, Password: password})
})

func (s *Service) HTTPClient() (*http.Client, error) {
	client, _, err := s.httpClient()
	return client, err
}

func (s *Service) httpClient() (*http.Client, bool, error) {
	if s == nil {
		return nil, false, errors.New("telegram service is unavailable")
	}
	return transport.Resolve(s.Client, s.Settings, s.Runtime)
}

// ResetHTTPClient releases component-owned idle HTTP connections on lifecycle stop.
func ResetHTTPClient() {
	transport.Reset()
}
