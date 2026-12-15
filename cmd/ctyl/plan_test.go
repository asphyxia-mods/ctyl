package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ctyl/internal/gitcache"
	"ctyl/internal/policy"
)

func writeLock(t *testing.T, dir, tag, version string) {
	t.Helper()
	lock := map[string]any{"contents": map[string]any{"packages": []map[string]string{
		{"name": "openjdk-21-jre", "url": "https://packages.wolfi.dev/os/x86_64/openjdk-21-jre-" + version + ".apk", "version": version, "architecture": "x86_64", "checksum": "Q1" + version},
		{"name": "ctyl-launch", "url": "./build/packages/x86_64/ctyl-launch-0.1.0-r0.apk", "version": "0.1.0-r0", "architecture": "x86_64", "checksum": "Q1local"},
	}}}
	data, _ := json.Marshal(lock)
	os.WriteFile(filepath.Join(dir, tag+".lock.json"), data, 0o644)
	os.WriteFile(filepath.Join(dir, tag+".apko.yaml"), []byte("include: images/runtime-base.apko.yaml\n"), 0o644)
}

// TestPlanDetectsNewWolfiPackages checks that a fresh resolution with a newer
// package triggers a rebuild while an identical one does not.
func TestPlanDetectsNewWolfiPackages(t *testing.T) {
	root := "../.."
	p, err := policy.Load(filepath.Join(root, "policy"))
	if err != nil {
		t.Fatal(err)
	}
	l, _ := p.Line(21)
	locks, state := t.TempDir(), t.TempDir()
	writeLock(t, locks, l.Tag, "21.0.13.1-r0")
	digest, err := inputsDigest(root, filepath.Join(locks, l.Tag+".apko.yaml"), filepath.Join(locks, l.Tag+".lock.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := json.Marshal(State{Tag: l.Tag, InputsDigest: digest, PolicyDigest: p.Digest, Status: "verified"})
	os.WriteFile(filepath.Join(state, l.Tag+".json"), st, 0o644)

	cache := gitcache.New(t.TempDir())
	cache.Offline = true
	c := commonFlags{root: root}
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)

	e, _ := planLine(c, p, l, cache, state, locks, "", false, now)
	if len(e.Reasons) != 0 {
		t.Fatalf("unchanged inputs triggered a rebuild: %v", e.Reasons)
	}

	writeLock(t, locks, l.Tag, "21.0.13.2-r0")
	e, _ = planLine(c, p, l, cache, state, locks, "", false, now)
	if len(e.Reasons) == 0 || !strings.Contains(strings.Join(e.Reasons, " "), "Wolfi resolution") {
		t.Fatalf("new Wolfi package not detected: %v", e.Reasons)
	}

	// Locally built package checksums must not cause rebuild loops.
	writeLock(t, locks, l.Tag, "21.0.13.1-r0")
	data, _ := os.ReadFile(filepath.Join(locks, l.Tag+".lock.json"))
	os.WriteFile(filepath.Join(locks, l.Tag+".lock.json"), []byte(strings.Replace(string(data), "Q1local", "Q1other", 1)), 0o644)
	if e, _ := planLine(c, p, l, cache, state, locks, "", false, now); len(e.Reasons) != 0 {
		t.Fatalf("local package checksum change triggered a rebuild: %v", e.Reasons)
	}
}

func TestPlanRetriesNonVerifiedAndPolicyChanges(t *testing.T) {
	root := "../.."
	p, _ := policy.Load(filepath.Join(root, "policy"))
	l, _ := p.Line(17)
	state := t.TempDir()
	st, _ := json.Marshal(State{Tag: l.Tag, PolicyDigest: "sha256:old", Status: "vulnerable"})
	os.WriteFile(filepath.Join(state, l.Tag+".json"), st, 0o644)
	cache := gitcache.New(t.TempDir())
	cache.Offline = true
	e, _ := planLine(commonFlags{root: root}, p, l, cache, state, "", "", false, time.Now())
	joined := strings.Join(e.Reasons, " ")
	if !strings.Contains(joined, "policy changed") || !strings.Contains(joined, "vulnerable") {
		t.Errorf("reasons %v", e.Reasons)
	}
}

func TestPlanRebuildsVendorLineOnNewVendorRelease(t *testing.T) {
	root := "../.."
	p, _ := policy.Load(filepath.Join(root, "policy"))
	l, _ := p.Line(21)
	state := t.TempDir()
	st, _ := json.Marshal(State{Tag: l.Tag, PolicyDigest: p.Digest, Status: "verified", Distribution: "corretto", DistributionVersion: "21.0.13.11.1-r0"})
	os.WriteFile(filepath.Join(state, l.Tag+".json"), st, 0o644)
	cache := gitcache.New(t.TempDir())
	cache.Offline = true
	latest := "21.0.13.11.1"
	defer func(orig func(policy.Distribution, policy.Line) (string, error)) { latestVendorVersion = orig }(latestVendorVersion)
	latestVendorVersion = func(d policy.Distribution, _ policy.Line) (string, error) {
		if d.Name != "corretto" {
			t.Fatalf("checked %s, want only the published distribution", d.Name)
		}
		return latest, nil
	}

	if e, _ := planLine(commonFlags{root: root}, p, l, cache, state, "", "", false, time.Now()); len(e.Reasons) != 0 {
		t.Fatalf("current vendor release triggered a rebuild: %v", e.Reasons)
	}
	latest = "21.0.9.9.1"
	if e, _ := planLine(commonFlags{root: root}, p, l, cache, state, "", "", false, time.Now()); len(e.Reasons) != 0 {
		t.Fatalf("older vendor release triggered a rebuild: %v", e.Reasons)
	}
	latest = "21.0.14.7.1"
	e, _ := planLine(commonFlags{root: root}, p, l, cache, state, "", "", false, time.Now())
	if !strings.Contains(strings.Join(e.Reasons, " "), "corretto 21.0.14.7.1 released") {
		t.Fatalf("new vendor release not detected: %v", e.Reasons)
	}
}

type vendorHistory struct {
	ancestryErr error
}

func (vendorHistory) TagDate(string, string) (string, error) {
	return probeNow.Format(time.RFC3339), nil
}

func (vendorHistory) Tags(string) (map[string]string, error) {
	return map[string]string{"jdk-17.0.22-ga": "1234567"}, nil
}

func (h vendorHistory) IsAncestor(string, string, string) (bool, error) {
	return h.ancestryErr == nil, h.ancestryErr
}

func TestPlanPreservesVendorRuntimeAndFlagsUnknownAncestry(t *testing.T) {
	p, err := policy.Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	l, _ := p.Line(17)
	state := t.TempDir()
	writeProbeState(t, state, State{Tag: l.Tag, Digest: digestNew, Promoted: true, Status: "verified",
		Distribution: "corretto", DistributionVersion: "17.0.22.7.1", RuntimeVersion: "17.0.22+7-LTS",
		SourceRepo: "https://example.invalid/vendor", SourceCommit: "abcdef0", PolicyDigest: p.Digest})
	original := latestVendorVersion
	t.Cleanup(func() { latestVendorVersion = original })
	latestVendorVersion = func(policy.Distribution, policy.Line) (string, error) { return "17.0.22.7.1", nil }
	entry, alerts := planLine(commonFlags{}, p, l, vendorHistory{}, state, "", "", true, probeNow)
	if entry.MinimumRuntime != "17.0.22" || !entry.PreferFresh || len(alerts) != 0 {
		t.Fatalf("forced rebuild: %+v alerts=%v", entry, alerts)
	}
	history := vendorHistory{ancestryErr: errors.New("commit absent in vendor fork")}
	entry, alerts = planLine(commonFlags{}, p, l, history, state, "", "", false, probeNow)
	if len(entry.Reasons) == 0 || !entry.PreferFresh || !strings.Contains(strings.Join(alerts, " "), "jdk-17.0.22-ga") {
		t.Fatalf("ancestry failure: %+v alerts=%v", entry, alerts)
	}
}

type java11History struct{ vendorHistory }

func (java11History) Tags(string) (map[string]string, error) {
	return map[string]string{"jdk-11.0.34-ga": "abcdef1"}, nil
}

func TestPlanHandlesMissingSourceWithNewGA(t *testing.T) {
	p, err := policy.Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	l, _ := p.Line(11)
	for _, tc := range []struct{ name, repo, commit string }{
		{"missing source", "", ""},
		{"missing repository", "", "abcdef0"},
		{"invalid commit", l.UpstreamRepo, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := t.TempDir()
			writeProbeState(t, state, State{Tag: l.Tag, Digest: digestNew, Promoted: true, Status: "verified",
				Distribution: "wolfi", RuntimeVersion: "11.0.33.1+0-wolfi-r1", PolicyDigest: p.Digest, UpstreamGA: "jdk-11.0.33.1-ga",
				SourceRepo: tc.repo, SourceCommit: tc.commit})
			entry, alerts := planLine(commonFlags{}, p, l, java11History{}, state, "", "", false, probeNow)
			if !strings.Contains(strings.Join(entry.Reasons, " "), "jdk-11.0.34-ga") || !strings.Contains(strings.Join(alerts, " "), "source") || !entry.PreferFresh {
				t.Errorf("missing source with newer GA: entry=%+v alerts=%v", entry, alerts)
			}
		})
	}
}
