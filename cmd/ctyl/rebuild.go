package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func rebuildReasons(previous, current State) []string {
	if previous.Digest == "" {
		return []string{"first recorded publication"}
	}
	var reasons []string
	javaChanged := previous.Distribution != current.Distribution ||
		javaVersion(previous) != javaVersion(current) ||
		previous.SourceCommit != current.SourceCommit || previous.SourceRepo != current.SourceRepo
	if javaChanged {
		reasons = append(reasons, "Java runtime/source updated")
	}
	if previous.Distribution == current.Distribution && previous.DistributionVersion != current.DistributionVersion {
		reasons = append(reasons, current.Distribution+" Java package updated")
	}
	if len(previous.Packages) > 0 && len(current.Packages) > 0 && packageVersions(previous, false) != packageVersions(current, false) {
		reasons = append(reasons, "Wolfi dependencies updated")
	}
	if previous.Revision != current.Revision || packageVersions(previous, true) != packageVersions(current, true) {
		reasons = append(reasons, "image/launcher sources updated")
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "other image inputs changed")
	}
	if !javaChanged && previous.RuntimeVersion != "" && current.RuntimeVersion != "" {
		if previous.SourceCommit != "" && current.SourceCommit != "" {
			reasons = append(reasons, "Java runtime/source unchanged")
		} else {
			reasons = append(reasons, "Java version unchanged; source comparison unavailable")
		}
	}
	return reasons
}

func packageVersions(s State, local bool) string {
	var packages []string
	for arch, versions := range s.Packages {
		for _, version := range versions {
			name, _, _ := strings.Cut(version, "=")
			if isJavaPackage(name) {
				continue
			}
			if strings.HasPrefix(name, "ctyl-") == local {
				packages = append(packages, arch+":"+version)
			}
		}
	}
	slices.Sort(packages)
	return strings.Join(packages, "\n")
}

const (
	changelogDepth          = 5
	changelogPackageChanges = 12
)

// ChangelogEntry describes what changed in one newly published image.
type ChangelogEntry struct {
	PublishedAt string   `json:"published_at"`
	Digest      string   `json:"digest"`
	RunURL      string   `json:"run_url,omitempty"`
	Changes     []string `json:"changes"`
}

// rotateChangelog prepends entry and keeps the newest changelogDepth entries.
func rotateChangelog(entry ChangelogEntry, history []ChangelogEntry) []ChangelogEntry {
	rotated := append([]ChangelogEntry{entry}, history...)
	return rotated[:min(len(rotated), changelogDepth)]
}

// changelogChanges lists the concrete differences between two published
// images. origins maps the current image's package names to their source
// package, so subpackages built together are reported once.
func changelogChanges(previous, current State, origins map[string]string) []string {
	if previous.Digest == "" {
		return []string{"first recorded publication"}
	}
	changes := javaChanges(previous, current)
	if len(previous.Packages) > 0 && len(current.Packages) > 0 {
		changes = append(changes, packageChanges(previous.Packages, current.Packages, origins)...)
	}
	if len(changes) > 0 {
		return changes
	}
	if previous.Revision != current.Revision {
		return []string{fmt.Sprintf("image/launcher sources changed (%s → %s)", shortRevision(previous.Revision), shortRevision(current.Revision))}
	}
	return []string{"other image inputs changed"}
}

func javaChanges(previous, current State) []string {
	var changes []string
	if previous.Distribution != current.Distribution {
		changes = append(changes, fmt.Sprintf("Java distribution %s %s → %s %s",
			previous.Distribution, previous.DistributionVersion, current.Distribution, current.DistributionVersion))
	}
	previousJava, currentJava := javaVersion(previous), javaVersion(current)
	switch {
	case previousJava != currentJava:
		changes = append(changes, fmt.Sprintf("Java %s → %s", previousJava, currentJava))
	case previous.SourceCommit != current.SourceCommit && previous.SourceCommit != "" && current.SourceCommit != "":
		changes = append(changes, fmt.Sprintf("Java source %s → %s", shortRevision(previous.SourceCommit), shortRevision(current.SourceCommit)))
	}
	if previous.Distribution == current.Distribution && previous.DistributionVersion != current.DistributionVersion {
		changes = append(changes, fmt.Sprintf("%s Java package %s → %s", current.Distribution, previous.DistributionVersion, current.DistributionVersion))
	}
	return changes
}

func javaVersion(s State) string {
	return strings.SplitN(s.RuntimeVersion, "+", 2)[0]
}

type packageTransition struct {
	label, from, to string
}

func (t packageTransition) String() string {
	switch {
	case t.from == "":
		return fmt.Sprintf("added %s %s", t.label, t.to)
	case t.to == "":
		return fmt.Sprintf("removed %s %s", t.label, t.from)
	default:
		return fmt.Sprintf("%s %s → %s", t.label, t.from, t.to)
	}
}

func packageChanges(previous, current map[string][]string, origins map[string]string) []string {
	arches := sortedUnion(slices.Collect(maps.Keys(previous)), slices.Collect(maps.Keys(current)))
	archesByTransition := map[packageTransition][]string{}
	for _, arch := range arches {
		before, after := versionsByName(previous[arch]), versionsByName(current[arch])
		for _, name := range sortedUnion(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after))) {
			if isJavaPackage(name) || before[name] == after[name] {
				continue
			}
			label := cmp.Or(origins[name], name)
			t := packageTransition{label, before[name], after[name]}
			if !slices.Contains(archesByTransition[t], arch) {
				archesByTransition[t] = append(archesByTransition[t], arch)
			}
		}
	}
	transitions := slices.SortedFunc(maps.Keys(archesByTransition), func(a, b packageTransition) int {
		return cmp.Or(cmp.Compare(a.label, b.label), cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	var changes []string
	for _, t := range transitions {
		change := t.String()
		if onArches := archesByTransition[t]; len(onArches) < len(arches) {
			change += " (" + strings.Join(onArches, ", ") + ")"
		}
		changes = append(changes, change)
	}
	if hidden := len(changes) - changelogPackageChanges; hidden > 0 {
		changes = append(changes[:changelogPackageChanges], fmt.Sprintf("and %d more package changes", hidden))
	}
	return changes
}

func versionsByName(packages []string) map[string]string {
	versions := map[string]string{}
	for _, p := range packages {
		name, version, _ := strings.Cut(p, "=")
		versions[name] = version
	}
	return versions
}

func isJavaPackage(name string) bool {
	return strings.HasPrefix(name, "openjdk-") || strings.HasPrefix(name, "ctyl-jdk-")
}

func sortedUnion(a, b []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(append(a, b...))))
}

func shortRevision(rev string) string {
	return rev[:min(len(rev), 12)]
}
