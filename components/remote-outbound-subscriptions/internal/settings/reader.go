//go:build !minimal

package settings

import (
	remotesettings "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions/settings"
	"github.com/AviaryDevs/solovey-ui/service"
)

type Reader struct{}

func (Reader) GetRemoteGroupAdaptation() (string, error) {
	return (&service.SettingService{}).GetComponentSettingString(remotesettings.GroupAdaptationKey)
}

func (Reader) GetRemoteConversionPolicy() (string, error) {
	return (&service.SettingService{}).GetComponentSettingString(remotesettings.ConversionPolicyKey)
}
