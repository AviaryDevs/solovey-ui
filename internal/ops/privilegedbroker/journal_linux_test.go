//go:build linux && !minimal

package privilegedbroker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

func publicCode(err error) ErrorCode {
	code, _ := brokerstate.PublicFailure(err)
	return code
}

func testJournalRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "solovey-ui-broker")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}
