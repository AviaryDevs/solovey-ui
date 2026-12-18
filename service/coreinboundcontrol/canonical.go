package coreinboundcontrol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

// exactStrings preserves an empty JSON array and does not mutate the snapshot input.
func exactStrings(values []string) []string {
	result := append([]string{}, values...)
	slices.Sort(result)
	return slices.Compact(result)
}

func digestBytes(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func digestValue(value any) string {
	content, _ := json.Marshal(value)
	return digestBytes(content)
}
