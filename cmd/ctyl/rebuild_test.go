package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"ctyl/internal/evaluate"
	"ctyl/internal/ociimage"
)

func TestRebuildReasons(t *testing.T) {
	base := State{Digest: "sha256:old", Distribution: "wolfi", DistributionVersion: "21-r0", RuntimeVersion: "21+wolfi-r0", SourceCommit: "abc", Revision: "image1",
		Packages: map[string][]string{"x86_64": {"glibc=1", "openjdk-21-jre=21-r0", "ctyl-launch=1"}}}
	tests := []struct {
		name      string
		change    func(*State)
		want      string
		unchanged bool
	}{
		{"dependency", func(s *State) {
			s.Packages = map[string][]string{"x86_64": {"ctyl-launch=1", "glibc=2", "openjdk-21-jre=21-r0"}}
		}, "Wolfi dependencies updated", true},
		{"java package revision", func(s *State) { s.DistributionVersion = "21-r1"; s.RuntimeVersion = "21+wolfi-r1" }, "wolfi Java package updated", true},
		{"java source", func(s *State) { s.SourceCommit = "def" }, "Java runtime/source updated", false},
		{"image source", func(s *State) { s.Revision = "image2" }, "image/launcher sources updated", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := base
			next.Digest = "sha256:new"
			tt.change(&next)
			got := rebuildReasons(base, next)
			if !slices.Contains(got, tt.want) || slices.Contains(got, "Java runtime/source unchanged") != tt.unchanged {
				t.Fatalf("got %v", got)
			}
		})
	}
	reordered := base
	reordered.Packages = map[string][]string{"x86_64": {"ctyl-launch=1", "openjdk-21-jre=21-r0", "glibc=1"}}
	if packageVersions(base, false) != packageVersions(reordered, false) {
		t.Fatal("package ordering changed comparison")
	}
}

func TestMetadataRetainsPublicationOnIdenticalRebuild(t *testing.T) {
	dir := t.TempDir()
	previous := State{Digest: "sha256:same", BuiltAt: "2026-11-17T10:00:00Z", PublishedAt: "2026-11-17T11:00:00Z", RunURL: "original-run", RebuildReasons: []string{"Wolfi dependencies updated"},
		Changelog: []ChangelogEntry{{Digest: "sha256:same", Changes: []string{"Wolfi dependencies updated"}}}}
	gate := GateResult{IndexDigest: previous.Digest, EvaluatedAt: time.Now(), Reports: []evaluate.Report{{JavaReleaseDate: "2026-11-17"}}}
	for name, value := range map[string]any{"previous.json": previous, "gate.json": gate} {
		data, _ := json.Marshal(value)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.json")
	if err := cmdMetadata([]string{"--report", filepath.Join(dir, "gate.json"), "--previous", filepath.Join(dir, "previous.json"), "--digest", previous.Digest, "--out", out}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got State
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.JavaReleaseDate != "2026-11-17" {
		t.Fatalf("release date lost: %q", got.JavaReleaseDate)
	}
	if got.BuiltAt != previous.BuiltAt || got.PublishedAt != previous.PublishedAt || got.RunURL != previous.RunURL || !slices.Equal(got.RebuildReasons, previous.RebuildReasons) || len(got.Changelog) != 1 {
		t.Fatalf("publication changed: %+v", got)
	}
}

func TestMetadataRequiresValidPreviousStateWhenProvided(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "gate.json")
	if err := writeJSON(report, GateResult{Tag: "java_21", IndexDigest: digestNew}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"missing":     "",
		"empty":       "",
		"truncated":   `{"tag":"java_21",`,
		"null":        `null`,
		"emptyObject": `{}`,
		"badField":    `{"tag":"java_21","digest":"sha256:old","changelog":"invalid"}`,
		"wrongTag":    `{"tag":"java_17","digest":"sha256:old"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "previous.json")
			if name != "missing" {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(dir, name+".json")
			if err := cmdMetadata([]string{"--report", report, "--digest", digestNew, "--previous", path, "--out", out}); err == nil {
				t.Fatal("accepted invalid previous state")
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("unexpected metadata output: %v", err)
			}
		})
	}
	out := filepath.Join(dir, "first.json")
	if err := cmdMetadata([]string{"--report", report, "--digest", digestNew, "--out", out}); err != nil {
		t.Fatal(err)
	}
	got, err := readState(out)
	if err != nil || len(got.Changelog) != 1 || !slices.Equal(got.Changelog[0].Changes, []string{"first recorded publication"}) {
		t.Fatalf("first publication: %+v, %v", got, err)
	}
}

func TestChangelogChanges(t *testing.T) {
	previous := State{Digest: "sha256:old", Distribution: "wolfi", DistributionVersion: "21.0.12.1-r0", RuntimeVersion: "21.0.12.1+wolfi-r0", SourceCommit: "abc", Revision: "rev1",
		Packages: map[string][]string{
			"x86_64":  {"glibc-2.44=2.44-r35", "ld-linux-2.44=2.44-r35", "zlib=1.4-r1", "gone=1-r0", "openjdk-21-jre=21.0.12.1-r0"},
			"aarch64": {"glibc-2.44=2.44-r35", "ld-linux-2.44=2.44-r35", "zlib=1.4-r1", "gone=1-r0", "openjdk-21-jre=21.0.12.1-r0"},
		}}
	current := State{Digest: "sha256:new", Distribution: "wolfi", DistributionVersion: "21.0.13.1-r0", RuntimeVersion: "21.0.13.1+wolfi-r0", SourceCommit: "def", Revision: "rev2",
		Packages: map[string][]string{
			"x86_64":  {"glibc-2.44=2.44-r36", "ld-linux-2.44=2.44-r36", "zlib=1.4-r2", "new=2-r0", "openjdk-21-jre=21.0.13.1-r0"},
			"aarch64": {"glibc-2.44=2.44-r36", "ld-linux-2.44=2.44-r36", "zlib=1.4-r1", "new=2-r0", "openjdk-21-jre=21.0.13.1-r0"},
		}}
	origins := map[string]string{"glibc-2.44": "glibc", "ld-linux-2.44": "glibc", "zlib": "zlib", "new": "new"}
	want := []string{
		"Java 21.0.12.1 → 21.0.13.1",
		"wolfi Java package 21.0.12.1-r0 → 21.0.13.1-r0",
		"glibc 2.44-r35 → 2.44-r36",
		"removed gone 1-r0",
		"added new 2-r0",
		"zlib 1.4-r1 → 1.4-r2 (x86_64)",
	}
	if got := changelogChanges(previous, current, origins); !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := changelogChanges(State{}, current, origins); !slices.Equal(got, []string{"first recorded publication"}) {
		t.Fatalf("first publication: %q", got)
	}
	sourcesOnly := previous
	sourcesOnly.Digest, sourcesOnly.Revision = "sha256:new", "rev2"
	if got := changelogChanges(previous, sourcesOnly, nil); !slices.Equal(got, []string{"image/launcher sources changed (rev1 → rev2)"}) {
		t.Fatalf("sources only: %q", got)
	}
}

func TestPackageChangesAreCapped(t *testing.T) {
	var before, after []string
	for i := range changelogPackageChanges + 3 {
		before = append(before, fmt.Sprintf("pkg%02d=1", i))
		after = append(after, fmt.Sprintf("pkg%02d=2", i))
	}
	got := packageChanges(map[string][]string{"x86_64": before}, map[string][]string{"x86_64": after}, nil)
	if len(got) != changelogPackageChanges+1 || got[len(got)-1] != "and 3 more package changes" {
		t.Fatalf("got %q", got)
	}
}

func TestMetadataRotatesChangelogOnNewDigest(t *testing.T) {
	dir := t.TempDir()
	var history []ChangelogEntry
	for i := range changelogDepth {
		history = append(history, ChangelogEntry{Digest: fmt.Sprintf("sha256:old%d", i), Changes: []string{"older"}})
	}
	previous := State{Digest: "sha256:old0", PublishedAt: "2026-11-17T11:00:00Z", Revision: "rev1", Changelog: history,
		Packages: map[string][]string{"x86_64": {"zlib=1.4-r1"}}}
	gate := GateResult{IndexDigest: "sha256:new", EvaluatedAt: time.Now(),
		Packages: map[string][]ociimage.Package{"x86_64": {{Name: "zlib", Version: "1.4-r2", Origin: "zlib"}}}}
	for name, value := range map[string]any{"previous.json": previous, "gate.json": gate} {
		data, _ := json.Marshal(value)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.json")
	if err := cmdMetadata([]string{"--report", filepath.Join(dir, "gate.json"), "--previous", filepath.Join(dir, "previous.json"),
		"--digest", gate.IndexDigest, "--revision", "rev1", "--run-url", "new-run", "--out", out}); err != nil {
		t.Fatal(err)
	}
	got, err := readState(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Changelog) != changelogDepth {
		t.Fatalf("changelog not rotated to %d entries: %+v", changelogDepth, got.Changelog)
	}
	newest := got.Changelog[0]
	if newest.Digest != gate.IndexDigest || newest.RunURL != "new-run" || !slices.Equal(newest.Changes, []string{"zlib 1.4-r1 → 1.4-r2"}) {
		t.Fatalf("newest entry: %+v", newest)
	}
	if got.Changelog[1].Digest != "sha256:old0" || got.Changelog[changelogDepth-1].Digest != fmt.Sprintf("sha256:old%d", changelogDepth-2) {
		t.Fatalf("history order: %+v", got.Changelog)
	}
}
