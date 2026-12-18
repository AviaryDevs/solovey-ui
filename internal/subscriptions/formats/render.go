package formats

import (
	shared "github.com/AviaryDevs/solovey-runtime/subscriptions/formats"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/validation"
)

const DefaultClashConfig = shared.DefaultClashConfig

type ClashUDPPolicy = shared.ClashUDPPolicy
type JSONOptions = shared.JSONOptions

func ParseClashUDPPolicy(value string) (ClashUDPPolicy, error) {
	return shared.ParseClashUDPPolicy(value)
}

func RenderClash(outbounds []map[string]any, template string, policies ...ClashUDPPolicy) (string, error) {
	return shared.RenderClash(outbounds, template, policies...)
}

func RenderXray(outbounds []map[string]any) (string, error) {
	return shared.RenderXray(outbounds)
}

func RenderJSON(outbounds []map[string]any, options JSONOptions) (string, error) {
	options.Policy = validation.Policy()
	return shared.RenderJSON(outbounds, options)
}
