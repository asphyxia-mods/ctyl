package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ctyl/internal/evaluate"
	"ctyl/internal/policy"
)

var javaRelease = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func runtimeRelease(major int, runtime string) (string, error) {
	version, _, _ := strings.Cut(runtime, "+")
	if major == 8 {
		version, _, _ = strings.Cut(version, "-b")
		if update, ok := strings.CutPrefix(version, "1.8.0_"); ok {
			version = "8.0." + update
		}
	}
	feature, _, _ := strings.Cut(version, ".")
	if !javaRelease.MatchString(version) || feature != strconv.Itoa(major) {
		return "", fmt.Errorf("invalid Java %d runtime version %q", major, runtime)
	}
	return version, nil
}

func (g GateResult) releaseVersion() (string, error) {
	if len(g.Reports) == 0 {
		return "", fmt.Errorf("%s: gate report has no architectures", g.Tag)
	}
	version, err := runtimeRelease(g.Line, g.Reports[0].RuntimeVersion)
	if err != nil {
		return "", err
	}
	for _, r := range g.Reports[1:] {
		if r.RuntimeVersion != g.Reports[0].RuntimeVersion {
			return "", fmt.Errorf("%s: inconsistent runtime versions", g.Tag)
		}
	}
	return version, nil
}

func (g GateResult) checkMinimumRuntime(minimum string) error {
	version, err := g.releaseVersion()
	if err != nil {
		return err
	}
	if minimum == "" {
		return nil
	}
	floor, err := runtimeRelease(g.Line, minimum)
	if err != nil {
		return err
	}
	if evaluate.CompareVersions(version, floor) < 0 {
		return fmt.Errorf("%s: refusing Java downgrade from %s to %s", g.Tag, floor, version)
	}
	return nil
}

func checkPromotion(p *policy.Policy, g GateResult, current *GateResult, now time.Time) error {
	l, ok := p.Line(g.Line)
	if !ok || l.Tag != g.Tag || !g.Promotable || g.PolicyDigest != p.Digest {
		return fmt.Errorf("%s: candidate lacks a passing gate under the active policy", g.Tag)
	}
	if !l.Supported(now) {
		return fmt.Errorf("%s: %s", g.Tag, supportEndedReason(l))
	}
	if g.EvaluatedAt.IsZero() || g.EvaluatedAt.After(now) {
		return fmt.Errorf("%s: invalid gate evaluation time %s", g.Tag, g.EvaluatedAt)
	}
	for _, o := range p.Overrides {
		if o.Line == g.Line && o.Active(g.EvaluatedAt) && !o.Active(now) {
			return fmt.Errorf("%s: override %s expired after evaluation, re-run the gate", g.Tag, o.File)
		}
	}
	minimum := ""
	if current != nil {
		if current.Tag != g.Tag || current.Line != g.Line {
			return fmt.Errorf("%s: live gate report is for %s", g.Tag, current.Tag)
		}
		if g.RunID <= current.RunID || g.RunID <= 0 {
			return fmt.Errorf("%s: candidate run %d must be newer than live run %d", g.Tag, g.RunID, current.RunID)
		}
		var err error
		minimum, err = current.releaseVersion()
		if err != nil {
			return fmt.Errorf("live gate report: %w", err)
		}
	}
	return g.checkMinimumRuntime(minimum)
}

func readGateReport(path string) (*GateResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g GateResult
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &g, nil
}

func cmdCheckPromotion(args []string) error {
	fs := flag.NewFlagSet("check-promotion", flag.ContinueOnError)
	var c commonFlags
	c.register(fs)
	report := fs.String("report", "", "candidate gate report")
	live := fs.String("current-report", "", "latest verified report for the current floating tag")
	if err := fs.Parse(args); err != nil {
		return err
	}
	g, err := readGateReport(*report)
	if err != nil {
		return err
	}
	var current *GateResult
	if *live != "" {
		current, err = readGateReport(*live)
		if err != nil {
			return err
		}
	}
	p, err := policy.Load(filepath.Join(c.root, c.policyDir))
	if err != nil {
		return err
	}
	now, err := c.time()
	if err != nil {
		return err
	}
	return checkPromotion(p, *g, current, now)
}
