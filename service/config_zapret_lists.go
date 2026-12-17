//go:build !minimal && !without_zapret

package service

import (
	"github.com/AviaryDevs/solovey-component-zapret/binding/engineinput"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func packInstalledZapretLists(input zapretactivation.Validation) (zapretactivation.Validation, error) {
	packed, err := engineinput.PackDefinitions(input.Definitions)
	if err != nil {
		return zapretactivation.Validation{}, err
	}
	input.Definitions = packed
	return input, nil
}
