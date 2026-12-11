//go:build !minimal

package remoteoutboundsubscriptions

import (
	settingsschema "github.com/AviaryDevs/solovey-backend/settings/schema"
	remotesettings "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions/settings"
	"github.com/AviaryDevs/solovey-ui/service"
)

func registerSettingContribution() func() {
	return service.RegisterSettingContribution(id, service.SettingContribution{
		Defaults: remotesettings.Defaults(),
		Fields: []settingsschema.Field{
			{Key: remotesettings.GroupAdaptationKey, Page: settingsschema.PageSettings, Group: settingsschema.GroupSubscription, Type: settingsschema.FieldTypeEnum, LabelKey: "remoteOutbound.setting.groupAdaptation", Options: remotesettings.GroupAdaptations(), Advanced: true, Order: 220},
			{Key: remotesettings.ConversionPolicyKey, Page: settingsschema.PageSettings, Group: settingsschema.GroupSubscription, Type: settingsschema.FieldTypeJSON, LabelKey: "remoteOutbound.setting.conversionPolicy", Advanced: true, Order: 230},
		},
		Validators: []service.SettingValidator{
			remotesettings.Validate,
		},
	})
}
