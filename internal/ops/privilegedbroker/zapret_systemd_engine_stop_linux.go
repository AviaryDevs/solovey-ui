//go:build linux && !minimal

package privilegedbroker

import "github.com/AviaryDevs/solovey-component-zapret/binding/engineexec"

const ZapretLuaBundlePath = engineexec.LuaBundlePath

// RunZapretEngineStop dispatches the broker's installed one-shot child mode.
func RunZapretEngineStop(args []string) (bool, error) { return engineexec.RunStop(args) }
