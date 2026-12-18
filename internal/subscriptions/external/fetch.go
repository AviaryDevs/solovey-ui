// Package external binds Panel's egress policy to the shared subscription transport.
package external

import (
	"context"
	"net"
	"net/http"
	"os"

	"github.com/AviaryDevs/solovey-backend/security/ssrf"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/external"
	"github.com/AviaryDevs/solovey-ui/logger"
)

var client = external.New(external.Policy{
	IsBlockedAddr: ssrf.IsBlockedAddr,
	Unrestricted:  func() bool { return os.Getenv("SUI_ALLOW_PRIVATE_SUB_URLS") == "true" },
	Warning:       logger.Warning,
})

func Fetch(rawURL string) (string, error) { return client.Fetch(rawURL) }
func FetchContext(ctx context.Context, rawURL string) (string, error) {
	return client.FetchContext(ctx, rawURL)
}
func FetchWithUserAgent(rawURL, agent string) (string, error) {
	return client.FetchWithUserAgent(rawURL, agent)
}
func FetchWithUserAgentContext(ctx context.Context, rawURL, agent string) (string, error) {
	return client.FetchWithUserAgentContext(ctx, rawURL, agent)
}
func FetchWithHeadersContext(ctx context.Context, rawURL, agent string, headers http.Header) (string, error) {
	return client.FetchWithHeadersContext(ctx, rawURL, agent, headers)
}
func FetchWithOutboundContext(ctx context.Context, rawURL, agent string, headers http.Header, outbound *http.Client) (string, error) {
	return client.FetchWithOutboundContext(ctx, rawURL, agent, headers, outbound)
}
func ProbeWithDialContext(ctx context.Context, target string, dial func(context.Context, string, string) (net.Conn, error)) (uint16, error) {
	return client.ProbeWithDialContext(ctx, target, dial)
}
func FetchOutbounds(rawURL string) ([]map[string]interface{}, error) {
	return client.FetchOutbounds(rawURL)
}
func ValidateURL(rawURL string) error { return client.ValidateURL(rawURL) }
func ValidateURLContext(ctx context.Context, rawURL string) error {
	return client.ValidateURLContext(ctx, rawURL)
}
