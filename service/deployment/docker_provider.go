package deployment

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AviaryDevs/solovey-platform/containerfacts"
	domain "github.com/AviaryDevs/solovey-ui/internal/deployment"
)

type DockerProvider struct{ now func() time.Time }

type dockerRuntimeFacts struct {
	NoNewPrivileges       bool     `json:"noNewPrivileges"`
	EffectiveCapabilities []string `json:"effectiveCapabilities"`
	RootReadOnly          bool     `json:"rootReadOnly"`
	DataWritable          bool     `json:"dataWritable"`
	CertificateWritable   bool     `json:"certificateWritable"`
	TemporaryTmpfs        bool     `json:"temporaryTmpfs"`
	RuntimeTmpfs          bool     `json:"runtimeTmpfs"`
	TUNDevice             bool     `json:"tunDevice"`
	UserNamespace         string   `json:"userNamespace"`
	NetworkMode           string   `json:"networkMode"`
	EngineMode            string   `json:"engineMode"`
}

func NewDockerProvider() *DockerProvider { return &DockerProvider{now: time.Now} }

func init() {
	registerRuntimeProvider("docker", func() Provider { return NewDockerProvider() })
}

func (*DockerProvider) ProviderID() string { return "local-docker-posture/v1" }
func (*DockerProvider) UpdateLifecycle() UpdateLifecycle {
	return UpdateLifecycleOperatorManaged
}

func (*DockerProvider) UpdatePresentation() UpdatePresentation {
	return UpdatePresentation{LegacyMode: "docker-operator-managed",
		LegacyReasonCodes: []string{"docker_runtime_operator_managed", "docker_socket_not_used"}}
}

func (*DockerProvider) BrokerPresentation(context.Context) BrokerPresentation {
	return BrokerPresentation{Transport: "external-container-operator", PeerPosture: "broker_unavailable"}
}

func (*DockerProvider) Capabilities(context.Context) domain.Capabilities {
	result := domain.Capabilities{Observe: domain.Available, Doctor: domain.Available, Migrate: domain.Unavailable,
		Rollback: domain.Unavailable, Reasons: []string{"docker_profile_changes_require_operator_recreate"}}
	result.Revision = domain.Revision(result)
	return result
}

func (p *DockerProvider) Observe(context.Context) (domain.Posture, error) {
	profileID := domain.ProfileID(strings.TrimSpace(os.Getenv("SOLOVEY_DEPLOYMENT_PROFILE")))
	profile, ok := domain.Lookup(profileID)
	if !ok || profile.Runtime != domain.RuntimeDocker || !DetectedDocker() {
		return domain.Posture{}, ErrProviderUnavailable
	}
	executable, err := os.Executable()
	if err != nil {
		return domain.Posture{}, err
	}
	info, err := os.Stat(executable)
	if err != nil {
		return domain.Posture{}, err
	}
	local, err := containerfacts.ObserveSelf()
	if err != nil {
		return domain.Posture{}, err
	}
	facts, reasons := projectDockerRuntime(profileID, local)
	dataRevision, err := localDirectoryRevision(os.Getenv("SUI_DB_FOLDER"))
	if err != nil {
		return domain.Posture{}, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	if p != nil && p.now != nil {
		now = p.now().UTC().Truncate(time.Second)
	}
	posture := domain.Posture{Schema: domain.SchemaV1, Profile: profileID, InstalledProfile: profileID, ActiveProfile: profileID, Runtime: domain.RuntimeDocker,
		PanelUID: uint32(max(local.UID, 0)), PanelGID: uint32(max(local.GID, 0)), PanelRoot: local.UID == 0,
		ServiceRevision: domain.Revision(struct {
			Path string
			Size int64
			Mode uint32
		}{filepath.Base(executable), info.Size(), uint32(info.Mode().Perm())}), DataRevision: dataRevision,
		HardeningRevision: domain.Revision(facts), ObservedAt: now.Unix(), ExpiresAt: now.Add(2 * time.Minute).Unix(), Reasons: reasons}
	// The panel intentionally has no docker.sock or daemon API. It can prove
	// in-container hardening, but cannot attest daemon mode or host/bridge
	// topology. Those remain explicit unknown facts until an operational
	// inspector supplies current evidence.
	if len(reasons) == 0 {
		posture.VerifiedProfile = profileID
	}
	domain.SetPostureRevision(&posture)
	return posture, nil
}

func (p *DockerProvider) Doctor(ctx context.Context) (domain.DoctorReport, error) {
	posture, err := p.Observe(ctx)
	capabilities := p.Capabilities(ctx)
	report := domain.DoctorReport{Capabilities: capabilities, GeneratedAt: time.Now().UTC().Unix()}
	if err != nil {
		report.Findings = append(report.Findings, domain.Finding{Code: "docker_posture_unavailable", Severity: domain.SeverityCritical,
			MessageKey: "deployment.doctor.dockerPostureUnavailable", Remediation: "set the packaged SOLOVEY_DEPLOYMENT_PROFILE value and recreate the container"})
		return domain.FinalizeDoctor(report), nil
	}
	report.Posture = &posture
	for _, reason := range posture.Reasons {
		severity := domain.SeverityCritical
		remediation := "restore the packaged container profile and recreate the container"
		if reason == "docker_network_mode_unattested" || reason == "docker_engine_mode_unattested" {
			severity = domain.SeverityWarning
			remediation = "verify this fact from the operator-controlled Docker engine; the panel has no daemon control channel"
		}
		report.Findings = append(report.Findings, domain.Finding{Code: reason, Severity: severity,
			MessageKey: "deployment.doctor." + reason, Remediation: remediation})
	}
	if posture.Profile == domain.DockerNetworkAdvanced {
		report.Findings = append(report.Findings, domain.Finding{Code: "experimental_profile", Severity: domain.SeverityWarning,
			MessageKey: "deployment.doctor.experimentalProfile", Remediation: "keep host-level recovery access before recreating the container"})
	}
	return domain.FinalizeDoctor(report), nil
}

func (*DockerProvider) Prepare(context.Context, FenceV1, domain.ProfileID) (string, error) {
	return "", ErrProviderUnavailable
}
func (*DockerProvider) Apply(context.Context, FenceV1, domain.ProfileID, string) error {
	return ErrProviderUnavailable
}
func (*DockerProvider) Verify(context.Context, FenceV1, domain.ProfileID, string) (domain.Posture, error) {
	return domain.Posture{}, ErrProviderUnavailable
}
func (*DockerProvider) Rollback(context.Context, FenceV1, domain.ProfileID, string) (domain.Posture, error) {
	return domain.Posture{}, ErrProviderUnavailable
}

func DetectedDocker() bool { return containerfacts.DockerCompatible() }

func projectDockerRuntime(profile domain.ProfileID, local containerfacts.Facts) (dockerRuntimeFacts, []string) {
	capabilities := effectiveCapabilities(local.EffectiveCapabilities, local.CapabilitiesKnown)
	facts := dockerRuntimeFacts{NoNewPrivileges: local.NoNewPrivileges, EffectiveCapabilities: capabilities,
		RootReadOnly: local.Mounts.Has("/", "ro", ""), DataWritable: local.Mounts.Has("/data", "rw", ""),
		CertificateWritable: local.Mounts.Has("/cert", "rw", ""), TemporaryTmpfs: local.Mounts.Has("/tmp", "rw", "tmpfs"),
		RuntimeTmpfs: local.Mounts.Has("/run/solovey-ui", "rw", "tmpfs"),
		TUNDevice:    local.TUNDevice, UserNamespace: local.UserNamespace, NetworkMode: "unattested", EngineMode: "unattested"}
	reasons := make([]string, 0, 12)
	if local.UID != 65532 || local.GID != 65532 {
		reasons = append(reasons, "docker_process_identity_mismatch")
	}
	if !facts.NoNewPrivileges {
		reasons = append(reasons, "docker_no_new_privileges_missing")
	}
	expectedCapabilities := []string{}
	if profile == domain.DockerNetworkAdvanced {
		expectedCapabilities = []string{"NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW"}
	}
	if strings.Join(capabilities, ",") != strings.Join(expectedCapabilities, ",") {
		reasons = append(reasons, "docker_capability_set_mismatch")
	}
	if !facts.RootReadOnly {
		reasons = append(reasons, "docker_root_filesystem_writable")
	}
	if !facts.DataWritable || !facts.CertificateWritable {
		reasons = append(reasons, "docker_bound_write_scope_mismatch")
	}
	if !facts.TemporaryTmpfs || !facts.RuntimeTmpfs {
		reasons = append(reasons, "docker_tmpfs_mismatch")
	}
	if profile == domain.DockerNetworkAdvanced && !local.TUNDevice {
		reasons = append(reasons, "docker_tun_device_missing")
	}
	if facts.UserNamespace == "unknown" {
		reasons = append(reasons, "docker_user_namespace_unattested")
	}
	reasons = append(reasons, "docker_network_mode_unattested", "docker_engine_mode_unattested")
	return facts, reasons
}

func effectiveCapabilities(bits uint64, known bool) []string {
	if !known {
		return []string{"UNKNOWN"}
	}
	names := map[uint]string{10: "NET_BIND_SERVICE", 12: "NET_ADMIN", 13: "NET_RAW"}
	result := make([]string, 0, 4)
	for bit := uint(0); bit < 64; bit++ {
		if bits&(uint64(1)<<bit) == 0 {
			continue
		}
		if name, ok := names[bit]; ok {
			result = append(result, name)
		} else {
			result = append(result, "EXCESS_"+strconv.FormatUint(uint64(bit), 10))
		}
	}
	sort.Strings(result)
	return result
}

func localDirectoryRevision(path string) (string, error) {
	path = filepath.Clean(path)
	if path == "." || !filepath.IsAbs(path) {
		return "", errors.New("container data directory is not explicit")
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) > 256 {
		return "", errors.New("container data directory is unavailable")
	}
	type fact struct {
		Name string
		Size int64
		Mode uint32
	}
	facts := make([]fact, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("container data entry is unsafe")
		}
		facts = append(facts, fact{entry.Name(), info.Size(), uint32(info.Mode().Perm())})
	}
	return domain.Revision(facts), nil
}
