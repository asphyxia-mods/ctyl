package main

import (
	"crypto/sha256"
	"encoding/hex"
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

func publicationCommand(name string, args ...string) *exec.Cmd {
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

func publicationRunner(t *testing.T) func(string, ...string) string {
	return func(name string, args ...string) string {
		t.Helper()
		out, err := publicationCommand(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
}

func TestMelangeBuildStopsOnFailure(t *testing.T) {
	setupPublicationCheckout(t)
	const script = `
export SOURCE_DATE_EPOCH=1
source scripts/lib.sh
fail=$1
exec 3>&1
melange() {
  echo "$1" >&3
  [[ $1 != "$fail" ]]
}
if ! melange_build recipe.yaml . x86_64,aarch64; then
  echo rejected
fi`
	run := publicationRunner(t)
	for fail, want := range map[string]string{
		"keygen": "keygen rejected",
		"build":  "keygen build rejected",
		"index":  "keygen build index rejected",
		"test":   "keygen build index index test rejected",
		"none":   "keygen build index index test",
	} {
		got := run("bash", "-c", script, "test", fail)
		if strings.Join(strings.Fields(got), " ") != want {
			t.Errorf("failure at %s: got %q, want %q", fail, got, want)
		}
	}
}

func TestRetryAfterPromotionBeforeMetadata(t *testing.T) {
	dir := setupPublicationCheckout(t)
	run := publicationRunner(t)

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
	manifestNew := []byte(`{"mediaType":"application/vnd.oci.image.index.v1+json"}`)
	sumNew := sha256.Sum256(manifestNew)
	liveDigest := "sha256:" + hex.EncodeToString(sumNew[:])
	gate := GateResult{Line: 21, Tag: "java_21", Distribution: "wolfi", IndexDigest: liveDigest, RunID: 2,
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
		w.Header().Set("Docker-Content-Digest", liveDigest)
		w.Write(manifestNew)
	}))
	defer registry.Close()
	repo := strings.TrimPrefix(registry.URL, "http://") + "/test/ctyl"
	confirmPromotion := func() {
		t.Helper()
		if out := run("scripts/promote.sh", selected, repo, liveDigest); !strings.Contains(out, "promoted=true") {
			t.Fatalf("promotion did not confirm the existing tag: %s", out)
		}
	}
	confirmPromotion()
	run("git", "remote", "remove", "origin")
	metadata := []string{selected, liveDigest, "java_21-pinned", "true", "run-2"}
	if out, err := publicationCommand("scripts/metadata.sh", metadata...).CombinedOutput(); err == nil {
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
		rejected := GateResult{Line: 21, Tag: "java_21", Distribution: "corretto", RunID: gate.RunID, IndexDigest: digestOld, Status: evaluate.StatusVulnerable}
		if err := writeJSON("state/gates/gate-java_21/corretto/gate.json", rejected); err != nil {
			t.Fatal(err)
		}
		run("scripts/record-state.sh", "state", repo, "retry")
		got := recorded()
		if got.Digest != liveDigest || got.Status != evaluate.StatusVerified || !got.Promoted || got.GateRunID != gate.RunID || len(got.Changelog) != 2 ||
			got.Changelog[0].Digest != liveDigest || !reflect.DeepEqual(got.Changelog[1:], old.Changelog) ||
			!reflect.DeepEqual(got.Changelog[0].Changes, []string{"glibc 2.44-r35 → 2.44-r36"}) {
			t.Fatalf("retry %d: incorrect recorded history: %+v", attempt, got)
		}
		latency := run("git", "show", "release-state:state/latency.jsonl")
		if strings.Count(latency, liveDigest) != 1 {
			t.Fatalf("retry %d: expected one latency record for the publication: %s", attempt, latency)
		}
	}

	rejection := gate
	rejection.RunID, rejection.Promotable, rejection.Status = 3, false, evaluate.StatusAwaiting
	if err := writeJSON("rejected/gates/java_21/wolfi/gate.json", rejection); err != nil {
		t.Fatal(err)
	}
	run("scripts/record-state.sh", "rejected", repo)
	gate.RunID = 4
	if err := writeJSON("build/java_21/wolfi/gate.json", gate); err != nil {
		t.Fatal(err)
	}
	run("scripts/metadata.sh", metadata...)
	run("scripts/record-state.sh", "state", repo, "reverified")
	run("scripts/record-state.sh", "state", repo, "retry")
	history := run("git", "show", "release-state:state/latency.jsonl")
	var statuses []string
	for line := range strings.Lines(history) {
		var entry State
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Digest != liveDigest {
			t.Fatalf("invalid history entry %q: %v", line, err)
		}
		statuses = append(statuses, entry.Status)
	}
	if !reflect.DeepEqual(statuses, []string{evaluate.StatusVerified, evaluate.StatusAwaiting, evaluate.StatusVerified}) {
		t.Fatalf("unexpected status history: %v", statuses)
	}
}

func TestRecordRejectionOfLiveDigest(t *testing.T) {
	for _, tc := range []struct {
		name, artifact, selected, rejectedDigest, wantStatus string
		wantRun                                              int64
	}{
		{"selected replacement failed tests", "java_17", "corretto", digestOld, evaluate.StatusVulnerable, 200},
		{"GitHub gate artifact directory", "gate-java_17", "", digestOld, evaluate.StatusVulnerable, 200},
		{"GitLab all candidates rejected", "java_17", "", digestOld, evaluate.StatusVulnerable, 200},
		{"unrelated rejection with selection", "gate-java_17", "corretto", digestNew, evaluate.StatusVerified, 100},
		{"no passing candidate prefers worst status", "java_17", "", digestNew, evaluate.StatusVulnerable, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupPublicationCheckout(t)
			run := publicationRunner(t)
			save := func(name string, value any) {
				t.Helper()
				if err := writeJSON(name, value); err != nil {
					t.Fatal(err)
				}
			}
			const record = "state/java_17.json"
			save(record, State{Line: 17, Tag: "java_17", Status: evaluate.StatusVerified, Promoted: true, Digest: digestOld, GateRunID: 100})
			run("git", "init", "-q", "-b", "main")
			run("git", "add", record)
			run("git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "previous release")
			run("git", "branch", "release-state")
			run("git", "remote", "add", "origin", dir)

			gates := filepath.Join("new-state", "gates", tc.artifact)
			rejected := GateResult{Line: 17, Tag: "java_17", Distribution: "wolfi", RunID: 200, IndexDigest: tc.rejectedDigest, Status: evaluate.StatusVulnerable}
			save(filepath.Join(gates, "wolfi", "gate.json"), rejected)
			if tc.selected != "" {
				save(filepath.Join(gates, tc.selected, "gate.json"), GateResult{Line: 17, Tag: "java_17", Distribution: tc.selected,
					RunID: 200, IndexDigest: "sha256:" + strings.Repeat("3", 64), Status: evaluate.StatusVerified, Promotable: true})
			} else {
				save(filepath.Join(gates, "corretto", "gate.json"), GateResult{Line: 17, Tag: "java_17", Distribution: "corretto",
					RunID: 200, IndexDigest: digestNew, Status: evaluate.StatusAwaiting})
			}
			if err := os.WriteFile(filepath.Join(gates, "selected.env"), []byte("TAG=java_17\nSELECTED="+tc.selected+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			run("scripts/record-state.sh", "new-state", "localhost:5000/review")
			var got State
			if err := json.Unmarshal([]byte(run("git", "show", "release-state:"+record)), &got); err != nil {
				t.Fatal(err)
			}
			if got.Digest != digestOld || got.Status != tc.wantStatus || got.GateRunID != tc.wantRun {
				t.Fatalf("want %s in run %d for the live digest, got status=%s run=%d digest=%s", tc.wantStatus, tc.wantRun, got.Status, got.GateRunID, got.Digest)
			}
			if tc.wantStatus != evaluate.StatusVerified {
				latency := run("git", "show", "release-state:state/latency.jsonl")
				if !strings.Contains(latency, `"digest":"`+digestOld+`"`) || !strings.Contains(latency, `"status":"`+tc.wantStatus+`"`) {
					t.Fatalf("retroactive status change not appended to latency.jsonl: %s", latency)
				}
			}
		})
	}
}

func TestMelangeRebuildPinsOnlyBuildEnvironment(t *testing.T) {
	setupPublicationCheckout(t)
	const script = `
export SOURCE_DATE_EPOCH=1
source scripts/lib.sh
ctyl() {
  [[ $1 == melange-pins && $2 == tested.apk ]] || return 1
  echo 'busybox=1.38.0-r4,glibc-2.44=2.44-r36'
}
melange() {
  case $1 in
    build) [[ $3 == --package-append && $4 == busybox=1.38.0-r4,glibc-2.44=2.44-r36 ]] ;;
    *) [[ $* != *--package-append* ]] ;;
  esac
}
melange_build recipe.yaml . x86_64 tested.apk
if melange_build recipe.yaml . x86_64 missing.apk; then
  exit 1
fi`
	publicationRunner(t)("bash", "-c", script)
}
