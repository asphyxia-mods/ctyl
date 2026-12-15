package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func copyPolicy(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	filepath.Walk("../../policy", func(p string, info os.FileInfo, err error) error {
		rel, _ := filepath.Rel("../../policy", p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	return dst
}

func TestRepositoryPolicyIsValid(t *testing.T) {
	p, err := Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Lines) == 0 || len(p.Advisories) == 0 || !strings.HasPrefix(p.Digest, "sha256:") {
		t.Fatalf("unexpected policy %+v", p)
	}
}

func TestInvalidPoliciesRejected(t *testing.T) {
	cases := map[string]string{
		"override without evidence": "kind: baseline\nline: 17\nrequire_commit: 8ea73158afc9f2c62f72df68beb8723032bf695e\nreason: x\napproved_by: me\nexpires: 2030-01-01\n",
		"override without expiry":   "kind: baseline\nline: 17\nrequire_commit: 8ea73158afc9f2c62f72df68beb8723032bf695e\nreason: x\napproved_by: me\nevidence: [https://x]\n",
		"abbreviated commit":        "kind: baseline\nline: 17\nrequire_commit: 8ea73158\nreason: x\napproved_by: me\nevidence: [https://x]\nexpires: 2030-01-01\n",
		"unknown field":             "kind: baseline\nline: 17\nrequire_commit: 8ea73158afc9f2c62f72df68beb8723032bf695e\nreason: x\napproved_by: me\nevidence: [https://x]\nexpires: 2030-01-01\nskip_gate: true\n",
		"unknown line":              "kind: verify\nadvisory: CVE-1\nline: 26\ndistribution: wolfi\nruntime_version: x\nreason: x\napproved_by: me\nevidence: [https://x]\nexpires: 2030-01-01\n",
		"verify unknown advisory":   "kind: verify\nadvisory: CVE-2099-0000\nline: 17\ndistribution: wolfi\nruntime_version: x\nreason: x\napproved_by: me\nevidence: [https://x]\nexpires: 2030-01-01\n",
		"verify unknown dist":       "kind: verify\nadvisory: CVE-2026-114938\nline: 17\ndistribution: wolli\nruntime_version: x\nreason: x\napproved_by: me\nevidence: [https://x]\nexpires: 2030-01-01\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := copyPolicy(t)
			os.WriteFile(filepath.Join(dir, "overrides", "bad.yaml"), []byte(body), 0o644)
			if _, err := Load(dir); err == nil {
				t.Error("invalid override accepted")
			}
		})
	}
}

func TestJava8VerificationRequiresDistributionVersion(t *testing.T) {
	dir := copyPolicy(t)
	override := `kind: verify
advisory: CVE-2026-114938
line: 8
distribution: wolfi
runtime_version: "1.8.0_514"
reason: reviewed backport
approved_by: reviewer
evidence: [https://example.invalid]
expires: 2030-01-01
`
	for _, version := range []string{"", "8.514-*", "8.514-r1"} {
		body := override
		if version != "" {
			body += "distribution_version: " + version + "\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "overrides", "java8.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Load(dir)
		if version == "8.514-r1" {
			if err != nil || len(p.Overrides) != 1 || p.Overrides[0].DistVersion != version {
				t.Fatalf("loading exact version: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "distribution_version") {
			t.Errorf("distribution_version %q: %v", version, err)
		}
	}
}

func TestPolicyDigestChangesWithAdvisories(t *testing.T) {
	dir := copyPolicy(t)
	before, _ := Load(dir)
	os.WriteFile(filepath.Join(dir, "advisories", "CVE-2099-0001.yaml"), []byte("id: CVE-2099-0001\nseverity: high\nlines:\n  \"21\":\n    status: affected\n"), 0o644)
	after, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if before.Digest == after.Digest {
		t.Error("policy digest unchanged after adding an advisory")
	}
}

func TestOverrideExpiry(t *testing.T) {
	o := Override{Expires: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}
	if !o.Active(time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)) || o.Active(time.Date(2026, 12, 1, 0, 0, 1, 0, time.UTC)) {
		t.Error("expiry is inclusive of the expiry date only")
	}
}

func TestInvalidGateEvidenceRejected(t *testing.T) {
	const affected = "id: EXAMPLE\nseverity: critical\nlines:\n  \"17\":\n    status: affected\n"
	const advisory = "advisories/example.yaml"
	for _, tc := range []struct{ name, file, body, want string }{
		{"invalid severity", "gate.yaml", "blocking_severities: [Critical, high]\n", "unknown blocking severity"},
		{"empty mitigation", advisory, affected + "mitigation: {}\n", "jdk_java_options"},
		{"blank mitigation", advisory, affected + "mitigation: {jdk_java_options: '  '}\n", "jdk_java_options"},
		{"blank fixed version", advisory, affected + "    fixed_versions: {wolfi: ''}\n", "invalid version"},
		{"placeholder fixed version", advisory, affected + "    fixed_versions: {wolfi: '17.0.x'}\n", "invalid version"},
		{"invalid affected version", advisory, affected + "    affected_through: {wolfi: unknown}\n", "invalid version"},
		{"misspelled distribution", advisory, affected + "    fixed_versions: {wolli: '17.0.22'}\n", "unknown distribution"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := copyPolicy(t)
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Load error = %v, want %q", err, tc.want)
			}
		})
	}
}
