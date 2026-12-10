//go:build linux && !minimal

package storageauthority

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-ui/internal/ops/mountevidence"
)

func TestProcdZapretProfileDefaultStorage(t *testing.T) {
	const stock = "/etc/solovey-ui/zapret.json"
	got, err := readProcdZapretProfile(stock, func(path string, mountID uint64) ([]byte, error) {
		if path != stock || mountID != 0 {
			t.Fatalf("default profile: %s, mount %d", path, mountID)
		}
		return []byte("default"), nil
	}, StorageSelection{}, nil, DurabilityEnvironment{})
	if err != nil || string(got) != "default" {
		t.Fatalf("default profile: %q, %v", got, err)
	}
}

func TestProcdZapretProfileSelectedStorage(t *testing.T) {
	const stock = "/etc/solovey-ui/zapret.json"
	const selected = "/opt/solovey-ui/zapret.json"
	env := selectedEnvironment(selectedMountFixture)
	proof, err := CreateDatabaseDurabilityProof(env.Storage.DatabaseFolder(), env)
	if err != nil {
		t.Fatal(err)
	}
	load := func() (DatabaseDurabilityProofV3, error) { return proof, nil }
	for _, test := range []struct {
		name        string
		mounts      string
		change      bool
		badProof    bool
		readErr     error
		wantRead    bool
		wantFailure bool
	}{
		{name: "explicit storage", wantRead: true},
		{name: "no fallback if absent", readErr: os.ErrNotExist, wantRead: true, wantFailure: true},
		{name: "no fallback if unsafe", readErr: os.ErrPermission, wantRead: true, wantFailure: true},
		{name: "no matching proof", badProof: true, wantFailure: true},
		{name: "profile overmount", mounts: selectedMountFixture + "45 44 8:2 /asset /opt/solovey-ui/zapret.json rw - ext4 /dev/other rw\n", wantFailure: true},
		{name: "database overmount", mounts: selectedMountFixture + "45 44 8:2 / /opt/solovey-ui/db rw - ext4 /dev/other rw\n", wantFailure: true},
		{name: "ambiguous mount", mounts: selectedMountFixture + "45 34 8:2 / /opt rw - ext4 /dev/other rw\n", wantFailure: true},
		{name: "replacement before read", mounts: strings.Replace(selectedMountFixture, "44 34", "45 34", 1), wantFailure: true},
		{name: "replacement during read", change: true, wantRead: true, wantFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			current := env
			if test.mounts != "" {
				current = selectedEnvironment(test.mounts)
			}
			loadProof := load
			if test.badProof {
				loadProof = func() (DatabaseDurabilityProofV3, error) { return DatabaseDurabilityProofV3{}, os.ErrNotExist }
			}
			reads := 0
			observe := current.Observe
			current.Observe = func(target string) (mountevidence.Fact, error) {
				if test.change && reads > 0 {
					return selectedEnvironment(strings.Replace(selectedMountFixture, "44 34", "45 34", 1)).Observe(target)
				}
				return observe(target)
			}
			got, err := readProcdZapretProfile(stock, func(path string, mountID uint64) ([]byte, error) {
				reads++
				if path != selected || mountID != proof.DatabaseMount.MountID {
					t.Fatalf("wrong selected profile: %s, mount %d", path, mountID)
				}
				return []byte("selected"), test.readErr
			}, env.Storage, loadProof, current)
			if reads > 1 || (reads == 1) != test.wantRead {
				t.Fatalf("reads: %d", reads)
			}
			if test.wantFailure {
				want := test.readErr
				if want == nil {
					want = ErrUnprovenDurableState
				}
				if len(got) != 0 || !errors.Is(err, want) {
					t.Fatalf("unverified data: %q, %v", got, err)
				}
			} else if err != nil || string(got) != "selected" {
				t.Fatalf("selected profile: %q, %v", got, err)
			}
		})
	}
}
