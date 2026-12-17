//go:build !minimal

package paidsubscriptions

import (
	paidsettings "github.com/AviaryDevs/solovey-component-paid-subscriptions/settings"
	"github.com/AviaryDevs/solovey-ui/service"
)

func registerSettingContribution() func() {
	return service.RegisterSettingContribution(id, service.SettingContribution{
		Defaults:   paidsettings.Defaults(),
		Internal:   paidsettings.InternalKeys(),
		Encrypted:  paidsettings.EncryptedKeys(),
		Fields:     paidsettings.Fields(),
		Validators: []service.SettingValidator{paidsettings.Validate},
	})
}
