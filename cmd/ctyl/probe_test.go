package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ctyl/internal/policy"
	"ctyl/internal/vendor"
)

type fakeRepo struct {
	etag    string
	index   string
	fetches int
}

func (f *fakeRepo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/x86_64/APKINDEX.tar.gz" {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	f.fetches++
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	tw.WriteHeader(&tar.Header{Name: "APKINDEX", Mode: 0o644, Size: int64(len(f.index))})
	tw.Write([]byte(f.index))
	tw.Close()
	gw.Close()
	w.Header().Set("ETag", f.etag)
	w.Write(buf.Bytes())
}

var probeNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

type fakeVendors struct {
	versions map[string]string
	calls    []string
}

func (f *fakeVendors) release(d policy.Distribution, l policy.Line, ifNoneMatch string) (VendorMemo, error) {
	f.calls = append(f.calls, l.Tag+"/"+d.Name)
	v := f.versions[l.Tag+"/"+d.Name]
	if ifNoneMatch == v {
		return VendorMemo{}, vendor.ErrNotModified
	}
	return VendorMemo{ETag: v, Version: v}, nil
}

func writeProbeState(t *testing.T, dir string, st State) {
	t.Helper()
	data, _ := json.Marshal(st)
	os.WriteFile(filepath.Join(dir, st.Tag+".json"), data, 0o644)
}

func probeFixture(t *testing.T) (prober, *fakeRepo, map[string]string, *policy.Policy, string) {
	t.Helper()
	repo := &fakeRepo{etag: `"1"`, index: "P:glibc\nV:2.44-r35\n\nP:openjdk-21-jre\nV:21.0.13.1-r0\n\nP:curl\nV:8.17.0-r0\n"}
	srv := httptest.NewServer(repo)
	t.Cleanup(srv.Close)
	tags := map[string]string{"jdk-21.0.13-ga": "a"}
	pr := prober{
		repository: srv.URL,
		userAgent:  "test",
		client:     srv.Client(),
		listTags:   func(string) (map[string]string, error) { return tags, nil },
		vendorRelease: func(policy.Distribution, policy.Line, string) (VendorMemo, error) {
			t.Fatal("a verified Wolfi line must not check vendor releases")
			return VendorMemo{}, nil
		},
	}
	stateDir := t.TempDir()
	writeProbeState(t, stateDir, State{Tag: "java_21", Distribution: "wolfi", Status: "verified",
		Packages: map[string][]string{"x86_64": {"glibc=2.44-r35", "openjdk-21-jre=21.0.13.1-r0"}}})
	p := &policy.Policy{
		Lines: []policy.Line{{Major: 21, Tag: "java_21", SecuritySupportUntil: probeNow.AddDate(1, 0, 0),
			UpstreamRepo: "https://example.invalid/jdk21u", UpstreamTagPattern: `^jdk-(21(?:\.\d+)*)-ga$`}},
		Default:       "wolfi",
		FallbackOrder: []string{"corretto", "temurin"},
		Distributions: map[string]policy.Distribution{
			"wolfi":    {Name: "wolfi", Kind: "wolfi", Packages: []string{"openjdk-{major}-jre"}},
			"corretto": {Name: "corretto", Kind: "corretto"},
			"temurin":  {Name: "temurin", Kind: "temurin"},
		},
	}
	return pr, repo, tags, p, stateDir
}

func TestProbeRecordsBaselineWithoutChange(t *testing.T) {
	pr, _, _, p, stateDir := probeFixture(t)
	memo, res := pr.probe(ProbeMemo{}, p, probeNow, stateDir, []string{"x86_64"})
	if res.Changed || len(res.Errors) > 0 {
		t.Fatalf("baseline reported %+v", res)
	}
	if memo.Indexes["x86_64"].ETag != `"1"` || memo.UpstreamGA["java_21"] != "jdk-21.0.13-ga" {
		t.Fatalf("baseline memo incomplete: %+v", memo)
	}
	if _, ok := memo.Indexes["x86_64"].Versions["curl"]; ok {
		t.Fatal("packages outside the published images must not be watched")
	}
}

func TestProbeReportsOnlyWatchedAdditions(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, []string{"x86_64"})

	repo.etag, repo.index = `"2"`, "P:glibc\nV:2.44-r35\n\nP:openjdk-21-jre\nV:21.0.13.1-r0\n\nP:curl\nV:8.17.0-r1\n"
	memo, res := pr.probe(memo, p, probeNow, stateDir, []string{"x86_64"})
	if res.Changed {
		t.Fatalf("an unrelated package triggered a change: %+v", res)
	}

	repo.etag, repo.index = `"3"`, "P:glibc\nV:2.44-r36\n\nP:openjdk-21-jre\nV:21.0.13.1-r0\n"
	_, res = pr.probe(memo, p, probeNow, stateDir, []string{"x86_64"})
	if !res.Changed || len(res.Reasons) != 1 || !strings.Contains(res.Reasons[0], "glibc 2.44-r36") {
		t.Fatalf("new glibc not reported: %+v", res)
	}
	if strings.Contains(res.Reasons[0], "2.44-r35") {
		t.Fatalf("a removed version was reported as published: %+v", res)
	}
}

func TestProbeSkipsDownloadWhenETagMatches(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, []string{"x86_64"})
	next, res := pr.probe(memo, p, probeNow, stateDir, []string{"x86_64"})
	if repo.fetches != 1 || res.Changed {
		t.Fatalf("fetches=%d result=%+v; want one download and no change", repo.fetches, res)
	}
	if len(next.Indexes["x86_64"].Versions["glibc"]) != 1 {
		t.Fatal("a 304 must keep the previous versions")
	}
}

func TestProbeRefreshesBaselineWhenWatchedPackagesChange(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	archs := []string{"x86_64"}
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, archs)
	publish := func(packages ...string) {
		writeProbeState(t, stateDir, State{Tag: "java_21", Distribution: "wolfi", Status: "verified",
			Packages: map[string][]string{"x86_64": packages}})
	}
	checkBaseline := func(fetches int) {
		t.Helper()
		next, res := pr.probe(memo, p, probeNow, stateDir, archs)
		if res.Changed || len(res.Errors) != 0 || repo.fetches != fetches {
			t.Fatalf("want a quiet baseline with %d downloads, got %d: %+v", fetches, repo.fetches, res)
		}
		memo = next
	}

	publish("glibc=2.44-r35", "curl=8.17.0-r0")
	checkBaseline(2)
	versions := memo.Indexes["x86_64"].Versions
	if _, removed := versions["openjdk-21-jre"]; removed || len(versions["curl"]) != 1 {
		t.Fatalf("stale package set after publication: %v", versions)
	}
	publish("curl=8.17.0-r0", "glibc=2.44-r35", "ctyl-launch=1-r0")
	checkBaseline(3)
	publish("ctyl-launch=2-r0", "glibc=2.44-r35", "curl=8.17.0-r0")
	checkBaseline(3)
	publish("curl=8.17.0-r0")
	checkBaseline(4)
	checkBaseline(4)

	repo.etag, repo.index = `"2"`, "P:curl\nV:8.17.0-r1\n"
	_, res := pr.probe(memo, p, probeNow, stateDir, archs)
	if !res.Changed || len(res.Reasons) != 1 || !strings.Contains(res.Reasons[0], "curl 8.17.0-r1") {
		t.Fatalf("new release for newly watched package missed: %+v", res)
	}
}

func TestProbeDetectsUpdatesDuringWatchSetChange(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	archs := []string{"x86_64"}
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, archs)
	writeProbeState(t, stateDir, State{Tag: "java_21", Distribution: "wolfi", Status: "verified",
		Packages: map[string][]string{"x86_64": {"glibc=2.44-r35", "curl=8.17.0-r0"}}})
	repo.etag, repo.index = `"2"`, "P:glibc\nV:2.44-r36\n\nP:curl\nV:8.17.0-r0\n"
	_, res := pr.probe(memo, p, probeNow, stateDir, archs)
	if !res.Changed || len(res.Reasons) != 1 || res.Reasons[0] != "Wolfi x86_64 published glibc 2.44-r36" {
		t.Fatalf("expected only the existing package update: %+v", res)
	}
}

func TestProbeReportsNewUpstreamGA(t *testing.T) {
	pr, _, tags, p, stateDir := probeFixture(t)
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, []string{"x86_64"})
	tags["jdk-21.0.14-ga"] = "b"
	_, res := pr.probe(memo, p, probeNow, stateDir, []string{"x86_64"})
	if !res.Changed || !strings.Contains(strings.Join(res.Reasons, " "), "jdk-21.0.14-ga") {
		t.Fatalf("new GA not reported: %+v", res)
	}
}

func TestProbeKeepsMemoOnFetchError(t *testing.T) {
	pr, _, _, p, stateDir := probeFixture(t)
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, []string{"x86_64"})
	pr.repository = "http://127.0.0.1:1"
	next, res := pr.probe(memo, p, probeNow, stateDir, []string{"x86_64"})
	if len(res.Errors) != 1 || res.Changed {
		t.Fatalf("want one error and no change, got %+v", res)
	}
	if next.Indexes["x86_64"].ETag != `"1"` {
		t.Fatal("a failed fetch must keep the previous memo")
	}
}

func TestProbeWatchesOnlyTheVendorOfAVendorLine(t *testing.T) {
	pr, _, _, p, stateDir := probeFixture(t)
	writeProbeState(t, stateDir, State{Tag: "java_21", Distribution: "corretto", Status: "verified"})
	vendors := &fakeVendors{versions: map[string]string{"java_21/corretto": "21.0.13.11.1", "java_21/temurin": "21.0.13+11"}}
	pr.vendorRelease = vendors.release

	memo, res := pr.probe(ProbeMemo{}, p, probeNow, stateDir, nil)
	if res.Changed || strings.Join(vendors.calls, ",") != "java_21/corretto" {
		t.Fatalf("baseline: result %+v, calls %v", res, vendors.calls)
	}
	memo, res = pr.probe(memo, p, probeNow, stateDir, nil)
	if res.Changed || memo.Vendors["java_21/corretto"].Version != "21.0.13.11.1" {
		t.Fatalf("an unchanged release must keep the memo without a change: %+v %+v", res, memo)
	}
	vendors.versions["java_21/corretto"] = "21.0.9.9.1"
	memo, res = pr.probe(memo, p, probeNow, stateDir, nil)
	if res.Changed || len(res.Errors) != 0 || memo.Vendors["java_21/corretto"].Version != "21.0.13.11.1" {
		t.Fatalf("an older release must not trigger or lower the baseline: %+v %+v", res, memo)
	}
	vendors.versions["java_21/corretto"] = "21.0.14.7.1"
	_, res = pr.probe(memo, p, probeNow, stateDir, nil)
	if !res.Changed || !strings.Contains(strings.Join(res.Reasons, " "), "corretto 21.0.14.7.1 released") {
		t.Fatalf("new vendor release not reported: %+v", res)
	}
}

func TestProbeWatchesAllFallbacksWhileBehindOrUnverified(t *testing.T) {
	for _, st := range []State{
		{Tag: "java_21", Distribution: "wolfi", Status: "verified", BehindUpstream: true},
		{Tag: "java_21", Distribution: "corretto", Status: "verified", BehindUpstream: true},
		{Tag: "java_21", Distribution: "corretto", Status: "vulnerable"},
	} {
		t.Run(st.Distribution+"/"+st.Status, func(t *testing.T) {
			pr, _, _, p, stateDir := probeFixture(t)
			writeProbeState(t, stateDir, st)
			vendors := &fakeVendors{versions: map[string]string{"java_21/corretto": "21.0.13.11.1", "java_21/temurin": "21.0.13+9"}}
			pr.vendorRelease = vendors.release
			memo, res := pr.probe(ProbeMemo{}, p, probeNow, stateDir, nil)
			if res.Changed || len(res.Errors) != 0 || strings.Join(vendors.calls, ",") != "java_21/corretto,java_21/temurin" {
				t.Fatalf("baseline: result %+v, calls %v", res, vendors.calls)
			}
			vendors.versions["java_21/temurin"] = "21.0.13+10"
			_, res = pr.probe(memo, p, probeNow, stateDir, nil)
			if !res.Changed || !strings.Contains(strings.Join(res.Reasons, " "), "temurin 21.0.13+10 released") {
				t.Fatalf("fallback release not reported: %+v (calls %v)", res, vendors.calls)
			}
		})
	}
}

func TestProbeKeepsBaselinesWhenStateUnavailable(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	writeProbeState(t, stateDir, State{Tag: "java_21", Distribution: "corretto", Status: "verified",
		Packages: map[string][]string{"x86_64": {"glibc=2.44-r35"}}})
	vendors := &fakeVendors{versions: map[string]string{"java_21/corretto": "21.0.13.11.1"}}
	pr.vendorRelease = vendors.release
	archs := []string{"x86_64"}
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, archs)
	repo.etag, repo.index = `"2"`, "P:glibc\nV:2.44-r36\n"
	vendors.versions["java_21/corretto"] = "21.0.14.7.1"
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "java_21.json"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{broken, t.TempDir()} {
		next, res := pr.probe(memo, p, probeNow, dir, archs)
		if len(res.Errors) == 0 || res.Changed || next.Indexes["x86_64"].ETag != `"1"` || next.Vendors["java_21/corretto"] != memo.Vendors["java_21/corretto"] {
			t.Fatalf("lost baseline on state error: %+v %+v", res, next)
		}
		memo = next
	}
	_, res := pr.probe(memo, p, probeNow, stateDir, archs)
	reasons := strings.Join(res.Reasons, " ")
	if !res.Changed || !strings.Contains(reasons, "corretto 21.0.14.7.1 released") || !strings.Contains(reasons, "glibc 2.44-r36") {
		t.Fatalf("missed release after recovery: %+v", res)
	}
}

func TestProbeKeepsWolfiBaselineAcrossMissingState(t *testing.T) {
	pr, repo, _, p, stateDir := probeFixture(t)
	archs := []string{"x86_64"}
	memo, _ := pr.probe(ProbeMemo{}, p, probeNow, stateDir, archs)
	repo.etag, repo.index = `"2"`, "P:glibc\nV:2.44-r36\n"
	missing := t.TempDir()
	for _, legacy := range []bool{false, true} {
		prev := memo
		if legacy {
			prev.StateTags = nil
		}
		for range 2 {
			next, res := pr.probe(prev, p, probeNow, missing, archs)
			if res.Changed || len(res.Errors) != 1 || next.Indexes["x86_64"].ETag != `"1"` {
				t.Fatalf("legacy=%v: lost Wolfi baseline: %+v %+v", legacy, next, res)
			}
			prev = next
		}
		_, res := pr.probe(prev, p, probeNow, stateDir, archs)
		if !res.Changed || !strings.Contains(strings.Join(res.Reasons, " "), "glibc 2.44-r36") {
			t.Fatalf("legacy=%v: missed release after recovery: %+v", legacy, res)
		}
	}
}

func TestProbeAllowsUnpublishedLines(t *testing.T) {
	pr, _, _, p, _ := probeFixture(t)
	dir := t.TempDir()
	memo := ProbeMemo{
		UpstreamGA: map[string]string{"java_21": "jdk-21.0.13-ga"},
		Indexes:    map[string]IndexMemo{"x86_64": {Versions: map[string][]string{"openjdk-17-jre": {"17.0.21-r0"}}}},
	}
	for range 2 {
		next, res := pr.probe(memo, p, probeNow, dir, []string{"x86_64"})
		if len(res.Errors) != 0 || res.Changed {
			t.Fatalf("missing first publication: %+v", res)
		}
		memo = next
	}
}
