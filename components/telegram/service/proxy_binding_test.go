//go:build !minimal

package telegram_test

import (
	"net/http"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	telegramservice "github.com/AviaryDevs/solovey-ui/components/telegram/service"
)

func TestTelegramProxyBindingUsesPanelSettingsAndAdmission(t *testing.T) {
	settingService := initSettingTestDB(t)
	enableTelegramForTest(t, settingService)
	t.Cleanup(telegramservice.ResetHTTPClient)
	set := func(key, value string) {
		t.Helper()
		if err := dbsqlite.DB().Model(model.Setting{}).Where("key = ?", key).Update("value", value).Error; err != nil {
			t.Fatal(err)
		}
	}
	set("telegramTransportMode", "proxy")
	set("telegramProxyURL", "https://8.8.8.8:8443")
	set("telegramProxyUsername", "proxy-user")
	svc := &telegramservice.Service{Settings: testTelegramSettings{}}
	client, err := svc.HTTPClient()
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy == nil {
		t.Fatal("accepted Panel settings did not reach the proxy transport")
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.telegram.org", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := transport.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil || proxy.User == nil || proxy.Scheme != "https" || proxy.Host != "8.8.8.8:8443" || proxy.User.Username() != "proxy-user" {
		t.Fatal("proxy address or username differs from the accepted settings")
	}
	set("telegramProxyURL", "http://127.0.0.1:8080")
	if rejected, err := svc.HTTPClient(); rejected != nil || err == nil {
		t.Fatal("unsafe proxy unexpectedly passed the Panel's admission policy")
	}
	result := svc.TestTelegram()
	if result.Success || result.ErrorClass != "proxy" {
		t.Fatalf("changed proxy setting bypassed admission or reused stale transport: %#v", result)
	}
}
