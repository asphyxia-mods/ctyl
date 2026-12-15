package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRolloutRejectsUnparsedSelectionFlags(t *testing.T) {
	t.Setenv("CTYL_PANEL_TOKEN", "local-test")
	oldDigest := "sha256:" + strings.Repeat("a", 64)
	manifestBody := []byte("{}")
	sum := sha256.Sum256(manifestBody)
	newDigest := "sha256:" + hex.EncodeToString(sum[:])
	var mu sync.Mutex
	state := map[string]string{"one": "running", "two": "running"}
	var stopped []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/v2/test/ctyl/manifests/java_21":
			w.Header().Set("Docker-Content-Digest", newDigest)
			w.Write(manifestBody)
		case "/api/client":
			pin := r.Host + "/test/ctyl:java_21@" + oldDigest
			fmt.Fprintf(w, `{"data":[
    {"attributes":{"identifier":"one","uuid":"one","name":"one","docker_image":%q}},
    {"attributes":{"identifier":"two","uuid":"two","name":"two","docker_image":%q}}
   ]}`, pin, pin)
		default:
			id, action, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/client/servers/"), "/")
			if !ok || state[id] == "" {
				http.NotFound(w, r)
				return
			}
			switch action {
			case "resources":
				fmt.Fprintf(w, `{"attributes":{"current_state":%q}}`, state[id])
			case "power":
				if state[id] == "running" {
					stopped = append(stopped, id)
					state[id] = "offline"
				} else {
					state[id] = "running"
				}
			case "settings/docker-image":
				w.WriteHeader(http.StatusNoContent)
			default:
				http.NotFound(w, r)
			}
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	record := fmt.Sprintf(`{"tag":"java_21","digest":%q,"status":"verified","promoted":true}`, newDigest)
	if err := os.WriteFile(filepath.Join(dir, "java_21.json"), []byte(record), 0600); err != nil {
		t.Fatal(err)
	}
	repo := strings.TrimPrefix(srv.URL, "http://") + "/test/ctyl"
	base := []string{"--repo", repo, "--url", srv.URL, "--state-dir", dir}
	for _, args := range [][]string{
		{"--yes", "true", "--servers", "one", "--window", "00:00-00:00"},
		{"--yes", "--servers", ""},
		{"--yes", "--servers", ", "},
		{"--yes", "--servers", "does-not-exist"},
		{"--yes", "--tags", "java_21, "},
	} {
		if err := rollout(append(base, args...)); err == nil {
			t.Fatalf("rollout %q succeeded with an invalid selection", args)
		}
	}
	reportPath := filepath.Join(t.TempDir(), "report.json")
	if err := rollout(append(base, "--yes=true", "--tags", " java_21 ", "--servers", "one", "--report", reportPath)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report not written: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(stopped) != 1 || stopped[0] != "one" {
		t.Fatalf("expected only the valid command to restart one, stopped=%v", stopped)
	}
}
