package coreinboundcontrol

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-runtime/core/inboundcapability"
)

func TestCapabilityResolverRevisionMatchesSource(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller location unavailable")
	}
	hash := sha256.New()
	for _, name := range []string{"identity.go", "provider_identity.go"} {
		content, err := os.ReadFile(filepath.Join(filepath.Dir(currentFile), name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(hash, "%s\x00", name)
		hash.Write([]byte(strings.ReplaceAll(string(content), "\r\n", "\n")))
	}
	revision := fmt.Sprintf("%x", hash.Sum(nil))
	// The legacy qualification ID binds the reviewed pair below. Relocation
	// does not invalidate a stored checkpoint, but drift in either owner does.
	if CapabilityResolverRevisionV1 != "ee299f34b48a339102fdca1f0230b715fc2b82cebf9f9627ec56f553f3ae06e4" ||
		revision != "d8a1cbedc23c61d11ff2850e9b5d55763d6daa95f905a37e399c0b83c0c9ed56" ||
		inboundcapability.ShapeRulesSHA256V1 != "8da0e522be31ae06730dbb1b61c1d6d8469225ce8b13fd9168e41bda07fff041" {
		t.Fatalf("unreviewed capability resolver: revision=%s panel=%s runtime=%s",
			CapabilityResolverRevisionV1, revision, inboundcapability.ShapeRulesSHA256V1)
	}
}

func TestModuleFilesAndShippedProfilesMatchPinnedIdentity(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller location unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", ".."))
	assertContains := func(path string, values ...string) {
		content, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range values {
			if !strings.Contains(string(content), value) {
				t.Fatalf("%s does not contain pinned value %q", path, value)
			}
		}
	}
	assertContains("go.mod", PinnedSingBoxModule+" "+PinnedSingBoxVersion, PinnedUTLSModule+" "+PinnedUTLSVersion)
	assertContains("go.sum", PinnedSingBoxModule+" "+PinnedSingBoxVersion+" "+PinnedSingBoxModuleSum,
		PinnedUTLSModule+" "+PinnedUTLSVersion+" "+PinnedUTLSModuleSum)
	assertContains(filepath.Join("windows", "build-windows.bat"), "build-windows.ps1", "%*")
	for _, path := range []string{"build.sh", "Dockerfile",
		filepath.Join("windows", "build-windows.ps1"), filepath.Join("scripts", "dev", "start-panel.ps1")} {
		assertContains(path, "with_utls")
	}
}
