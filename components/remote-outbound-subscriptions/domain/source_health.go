//go:build !minimal

package remote

import (
	"encoding/json"

	feature "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions/domain"
	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
	subexternal "github.com/AviaryDevs/solovey-ui/internal/subscriptions/external"
)

func PrepareSourceHealthCheck(raw json.RawMessage) (json.RawMessage, error) {
	return feature.PrepareSourceHealthCheck(raw, subexternal.ValidateURL)
}

func projectSourceHealth(s *RemoteOutboundSubscription) error {
	policy, err := feature.ParseSourceHealthCheck(s.HealthCheck)
	if err != nil {
		return err
	}
	s.HealthTargetID = ""
	if policy.Enabled {
		s.HealthTargetID = coreruntime.ProbeTargetID(policy.URL)
	}
	return nil
}
