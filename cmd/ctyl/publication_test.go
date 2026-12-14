package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"ctyl/internal/evaluate"
	"ctyl/internal/ociimage"
	"ctyl/internal/policy"
)

func setupPublicationCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, path := range []string{"scripts", "policy", "cmd", "internal"} {
		if err := os.CopyFS(filepath.Join(dir, path), os.DirFS(filepath.Join("../..", path))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

func TestRetryAfterPromotionBeforeMetadata(t *testing.T) {
	dir := setupPublicationCheckout(t)
	command := func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command(name, args...)
		cmd.Env = []string{
			"PATH=" + filepath.Join(runtime.GOROOT(), "bin") + ":" + os.Getenv("PATH"),
			"GIT_ALLOW_PROTOCOL=file", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GOPROXY=off",
		}
		for _, k := range []string{"HOME", "GOPATH", "GOCACHE", "GOMODCACHE", "TMPDIR"} {
			if v, ok := os.LookupEnv(k); ok {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		return cmd
	}
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}

	const record = "state/java_21.json"
	old := State{Line: 21, Tag: "java_21", Distribution: "wolfi", RuntimeVersion: "21.0.13+10", Digest: digestOld, GateRunID: 1,
		Packages:  map[string][]string{"x86_64": {"glibc=2.44-r35"}},
		Changelog: []ChangelogEntry{{Digest: digestOld, Changes: []string{"prior change"}}}}
	if err := writeJSON(record, old); err != nil {
		t.Fatal(err)
	}
	run("git", "init", "-q", "-b", "main")
	run("git", "add", record)
	run("git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "prior publication")
	run("git", "branch", "release-state")
	run("git", "rm", "-q", record)
	run("git", "add", "policy")
	run("git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "current policy")
	run("git", "remote", "add", "origin", dir)
	recorded := func() State {
		t.Helper()
		var s State
		if err := json.Unmarshal([]byte(run("git", "show", "release-state:"+record)), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	p, err := policy.Load("policy")
	if err != nil {
		t.Fatal(err)
	}
	gate := GateResult{Line: 21, Tag: "java_21", Distribution: "wolfi", IndexDigest: digestNew, RunID: 2,
		PolicyDigest: p.Digest, EvaluatedAt: time.Now(), Reports: []evaluate.Report{{RuntimeVersion: old.RuntimeVersion}},
		Promotable: true, Status: "verified", Packages: map[string][]ociimage.Package{"x86_64": {{Name: "glibc", Version: "2.44-r36"}}}}
	if err := writeJSON("build/java_21/wolfi/gate.json", gate); err != nil {
		t.Fatal(err)
	}
	const selected = "build/java_21/selected.env"
	const env = "TAG=java_21\nSELECTED=wolfi\nIMAGE=build/java_21/wolfi/image.tar\nINPUTS_DIGEST=inputs\nREVISION=rev2\n"
	if err := os.WriteFile(selected, []byte(env), 0600); err != nil {
		t.Fatal(err)
	}
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/test/ctyl/manifests/java_21" {
			t.Errorf("unexpected registry request: %s %s", r.Method, r.URL)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Docker-Content-Digest", digestNew)
		w.Write([]byte("{}"))
	}))
	defer registry.Close()
	repo := strings.TrimPrefix(registry.URL, "http://") + "/test/ctyl"
	confirmPromotion := func() {
		t.Helper()
		if out := run("scripts/promote.sh", selected, repo, digestNew); !strings.Contains(out, "promoted=true") {
			t.Fatalf("promotion did not confirm the existing tag: %s", out)
		}
	}
	confirmPromotion()
	run("git", "remote", "remove", "origin")
	metadata := []string{selected, digestNew, "java_21-pinned", "true", "run-2"}
	if out, err := command("scripts/metadata.sh", metadata...).CombinedOutput(); err == nil {
		t.Fatalf("metadata succeeded without access to origin: %s", out)
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatalf("failed metadata produced an artifact: %v", err)
	}
	run("git", "remote", "add", "origin", dir)
	for attempt := 1; attempt <= 2; attempt++ {
		confirmPromotion()
		run("scripts/metadata.sh", metadata...)
		if attempt == 1 && !reflect.DeepEqual(recorded(), old) {
			t.Fatal("publication changed release-state before the record job")
		}
		run("scripts/record-state.sh", "state", repo, "retry")
		got := recorded()
		if got.Digest != digestNew || !got.Promoted || got.GateRunID != gate.RunID || len(got.Changelog) != 2 ||
			got.Changelog[0].Digest != digestNew || !reflect.DeepEqual(got.Changelog[1:], old.Changelog) ||
			!reflect.DeepEqual(got.Changelog[0].Changes, []string{"glibc 2.44-r35 → 2.44-r36"}) {
			t.Fatalf("retry %d: incorrect recorded history: %+v", attempt, got)
		}
		latency := run("git", "show", "release-state:state/latency.jsonl")
		if strings.Count(latency, digestNew) != 1 {
			t.Fatalf("retry %d: expected one latency record for the publication: %s", attempt, latency)
		}
	}
}
