package singboxconfig

import "encoding/json"

func PrepareRuntimeAssets(mergedBytes json.RawMessage) ([]byte, error) {
	if err := EnsureManagedRuleSetsForConfig(mergedBytes); err != nil {
		return nil, err
	}
	runtimeConfig, err := RewriteManagedRuleSetsForRuntime(mergedBytes)
	if err != nil {
		return nil, err
	}
	return runtimeConfig, nil
}
