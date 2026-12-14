package main

import (
	"strings"
	"testing"
	"time"

	"ctyl/internal/evaluate"
	"ctyl/internal/policy"
)

func TestMinimumRuntime(t *testing.T) {
	for _, tt := range []struct {
		line             int
		runtime, minimum string
		allowed          bool
	}{
		{17, "17.0.21.1+0-wolfi-r1", "17.0.22+7-LTS", false},
		{17, "17.0.21+11", "17.0.21.1", false},
		{17, "17.0.21.1+0-wolfi-r1", "17.0.21.1+2-LTS", true},
		{21, "21.0.10+-wolfi-r0", "21.0.9+10", true},
		{8, "1.8.0_512-b12", "1.8.0_514", false},
		{8, "1.8.0_514", "8.0.514", true},
		{21, "17.0.22+7", "", false},
		{21, "", "21.0.13", false},
		{21, "21.0.13", "unknown", false},
	} {
		g := GateResult{Line: tt.line, Reports: []evaluate.Report{{RuntimeVersion: tt.runtime}}}
		if err := g.checkMinimumRuntime(tt.minimum); (err == nil) != tt.allowed {
			t.Errorf("Java %d: runtime %q, minimum %q: %v", tt.line, tt.runtime, tt.minimum, err)
		}
	}
}

func TestPromotionChecksLiveRuntimeAndRunOrder(t *testing.T) {
	p, err := policy.Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	g := GateResult{Tag: "java_17", Line: 17, PolicyDigest: p.Digest, Promotable: true, RunID: 5,
		EvaluatedAt: now, Reports: []evaluate.Report{{RuntimeVersion: "17.0.21.1+0-wolfi-r1"}}}
	current := g
	current.RunID = 4
	if err := checkPromotion(p, g, &current, now); err != nil {
		t.Fatal(err)
	}
	current.RunID = 5
	if err := checkPromotion(p, g, &current, now); err == nil {
		t.Fatal("same run accepted for another digest")
	}
	current.RunID = 4
	current.Reports = []evaluate.Report{{RuntimeVersion: "17.0.22+7-LTS"}}
	if err := checkPromotion(p, g, &current, now); err == nil || !strings.Contains(err.Error(), "downgrade") {
		t.Fatalf("newer run with older Java: %v", err)
	}
	current.Reports = nil
	if err := checkPromotion(p, g, &current, now); err == nil {
		t.Fatal("accepted a live report without runtime evidence")
	}
}

func TestPromotionRechecksTimeDependentPolicy(t *testing.T) {
	p, err := policy.Load("../../policy")
	if err != nil {
		t.Fatal(err)
	}
	l, _ := p.Line(27)
	g := GateResult{Tag: l.Tag, Line: l.Major, PolicyDigest: p.Digest, Promotable: true,
		EvaluatedAt: l.SecuritySupportUntil, Reports: []evaluate.Report{{RuntimeVersion: "27.0.1+5"}}}
	if err := checkPromotion(p, g, nil, g.EvaluatedAt.Add(23*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := checkPromotion(p, g, nil, g.EvaluatedAt.Add(24*time.Hour)); err == nil {
		t.Fatal("promotion after support ended")
	}
	g.EvaluatedAt = l.SecuritySupportUntil.AddDate(0, 0, -2)
	p.Overrides = []policy.Override{{Kind: policy.OverrideAcceptMitigated, Line: l.Major, Expires: g.EvaluatedAt}}
	if err := checkPromotion(p, g, nil, g.EvaluatedAt.Add(24*time.Hour)); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("promotion after override expiry: %v", err)
	}
	g.EvaluatedAt = g.EvaluatedAt.Add(24 * time.Hour)
	if err := checkPromotion(p, g, nil, g.EvaluatedAt); err != nil {
		t.Fatalf("fresh gate after expiry: %v", err)
	}
	g.PolicyDigest = "outdated"
	if err := checkPromotion(p, g, nil, g.EvaluatedAt); err == nil {
		t.Fatal("accepted obsolete policy")
	}
}
