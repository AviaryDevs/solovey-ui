//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"github.com/google/nftables"
	"golang.org/x/sys/unix"
)

func TestInstalledZapretProcdRegistersOnlyUnderProcdAuthority(t *testing.T) {
	client := procdManifestClientFixture()
	client.CgroupPolicy = CgroupOptional
	client.CgroupAuthorityRevision = CgroupAuthorityRevisionV1
	manifest, err := FinalizeManifest(Manifest{Schema: ManifestSchemaProcd, ApplicationOwnerRevision: strings.Repeat("1", 64), Clients: []ClientManifest{client}})
	if err != nil {
		t.Fatal(err)
	}
	resolve := func([]json.RawMessage, []zapretactivation.Request, map[string]json.RawMessage, func(int, int) error) (InstalledZapretStrategies, error) {
		t.Fatal("registration must not resolve strategy inputs")
		return InstalledZapretStrategies{}, nil
	}
	readProfile := func(string, func(string, uint64) ([]byte, error)) ([]byte, error) {
		t.Fatal("registration must not read the profile")
		return nil, nil
	}
	for _, tt := range []struct {
		name     string
		manifest Manifest
		denyPort uint32
		profile  ReadProcdZapretProfile
		want     bool
	}{
		{name: "procd file journal", manifest: manifest, profile: readProfile, want: true},
		{name: "systemd manifest", manifest: Manifest{Schema: ManifestSchemaSystemd}, profile: readProfile},
		{name: "inherited systemd owner", manifest: manifest, denyPort: 1, profile: readProfile},
		{name: "missing profile source", manifest: manifest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := NewRegistry()
			server, err := NewServer(reg, &FileJournal{}, ManifestAttestor{Manifest: tt.manifest}, "boot")
			if err != nil {
				t.Fatal(err)
			}
			err = RegisterInstalledZapret(t.Context(), server, StandaloneOwned, &ListenerSet{deny: zapretDenyIdentity{port: tt.denyPort}}, resolve, tt.profile)
			if (err == nil) != tt.want {
				t.Fatalf("registration error: %v", err)
			}
			want := []Verb{VerbCapabilities}
			if tt.want {
				want = append(want, VerbZapretAcquire, VerbZapretConfirm, VerbZapretObserve, VerbZapretRelease, VerbZapretValidate)
			}
			slices.Sort(want)
			got := reg.Verbs(RolePanel)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Fatalf("Panel operations = %v, admitted = %t", got, tt.want)
			}
			if got := reg.Verbs(RoleSSHProof); len(got) != 0 {
				t.Fatalf("SSH proof client received Zapret operations: %v", got)
			}
		})
	}
}

func TestReadZapretAssetOnSelectedMount(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires a root-owned, non-writable ancestor chain")
	}
	root, err := os.MkdirTemp("/run", "solovey-zapret-profile-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	profile := filepath.Join(root, "zapret.json")
	if err := os.WriteFile(profile, []byte("{}"), 0o444); err != nil {
		t.Fatal(err)
	}
	var st unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, profile, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID, &st); err != nil || st.Mask&unix.STATX_MNT_ID == 0 {
		t.Fatalf("test mount identity: %v", err)
	}
	if got, err := readZapretAssetOnMount(profile, 32<<10, st.Mnt_id); err != nil || string(got) != "{}" {
		t.Fatalf("trusted asset: %q, %v", got, err)
	}
	if _, err := readZapretAssetOnMount(profile, 32<<10, st.Mnt_id+1); err == nil {
		t.Fatal("read file on a different mount")
	}
	link := filepath.Join(root, "symlink.json")
	if err := os.Symlink(profile, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readZapretAssetOnMount(link, 32<<10, st.Mnt_id); err == nil {
		t.Fatal("read symlink on the verified mount")
	}
	if err := os.Chmod(root, 0o770); err != nil {
		t.Fatal(err)
	}
	if _, err := readZapretAssetOnMount(profile, 32<<10, st.Mnt_id); err == nil {
		t.Fatal("read through a group-writable directory")
	}
}

func TestInstalledZapretProcdRequiresCurrentPanelMainPID(t *testing.T) {
	layout, _ := zapretInstallationLayout(StandaloneOwned)
	owner := installedZapret{layout: layout}
	peer := PeerIdentity{UID: 1001, hasLiveness: true, Supervisor: "procd", CgroupPolicy: CgroupOptional,
		ManifestClient: "panel", SupervisorRelation: ProcdRelationMain, PID: 101, SupervisorPID: 101, StartTime: "99", SupervisorStart: "99"}
	if !zapretPanelPeer(peer, true) || zapretPanelPeer(peer, false) {
		t.Fatal("the attested procd main process has the wrong authority")
	}
	batch := strings.Repeat("a", 64)
	payload, err := json.Marshal(zapretactivation.Retirement{BatchID: batch})
	if err != nil {
		t.Fatal(err)
	}
	call := Request{Payload: payload}
	for name, change := range map[string]func(*PeerIdentity){
		"root":         func(p *PeerIdentity) { p.UID = 0 },
		"readiness":    func(p *PeerIdentity) { p.CapabilitiesOnly = true },
		"other client": func(p *PeerIdentity) { p.ManifestClient = "ssh-proof" },
		"wrong PID":    func(p *PeerIdentity) { p.SupervisorPID++ },
		"reused PID":   func(p *PeerIdentity) { p.SupervisorStart = "44" },
		"no pidfd":     func(p *PeerIdentity) { p.hasLiveness = false },
		"descendant":   func(p *PeerIdentity) { p.SupervisorRelation = ProcdRelationAncestor },
	} {
		t.Run(name, func(t *testing.T) {
			other := peer
			change(&other)
			if zapretPanelPeer(other, true) {
				t.Fatal("unexpected procd Zapret peer authority")
			}
			if _, err := owner.observe(t.Context(), call, other); publicCode(err) != CodeValidation {
				t.Fatalf("observation was not rejected before accessing state: %v", err)
			}
			if _, err := owner.retire(t.Context(), call, other); publicCode(err) != CodeValidation {
				t.Fatalf("retirement was not rejected before accessing state: %v", err)
			}
		})
	}
}

func TestInstalledZapretDoesNotTrustFirewallTableName(t *testing.T) {
	for name, hook := range map[string]*nftables.ChainHook{
		"output": nftables.ChainHookOutput, "mangle_postrouting": nftables.ChainHookPostrouting,
	} {
		chain := &nftables.Chain{Table: &nftables.Table{Name: "fw4", Family: nftables.TableFamilyINet},
			Name: name, Hooknum: hook, Priority: nftables.ChainPriorityFilter}
		if err := checkZapretHookInventory(t.Context(), []*nftables.Chain{chain}, nil, false, false, false, nil); !errors.Is(err, errZapretForeignHooks) {
			t.Errorf("unqualified fw4 %s hook was not refused: %v", name, err)
		}
	}
}
