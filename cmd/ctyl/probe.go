package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"ctyl/internal/apkindex"
	"ctyl/internal/evaluate"
	"ctyl/internal/policy"
	"ctyl/internal/vendor"
)

// ProbeMemo is what the previous probe saw. Absent entries are a baseline:
// they are recorded without reporting a change.
type ProbeMemo struct {
	Indexes   map[string]IndexMemo `json:"indexes"`
	StateTags map[string]bool      `json:"state_tags"`
	// UpstreamGA maps a line tag to the newest upstream GA tag seen.
	UpstreamGA map[string]string `json:"upstream_ga"`
	// Vendors maps "<line tag>/<distribution>" to its latest vendor release,
	// for lines where a vendor release can change the published image.
	Vendors map[string]VendorMemo `json:"vendors"`
}

type VendorMemo struct {
	ETag    string `json:"etag"`
	Version string `json:"version"`
}

type IndexMemo struct {
	ETag string `json:"etag"`
	// Versions includes every watched name, even if the index has no match.
	Versions map[string][]string `json:"versions"`
}

func (m ProbeMemo) watchedState(p *policy.Policy, l policy.Line) bool {
	if m.StateTags != nil {
		return m.StateTags[l.Tag]
	}
	for _, pkg := range p.Distributions[p.Default].Packages {
		for _, index := range m.Indexes {
			if _, found := index.Versions[policy.Expand(pkg, l)]; found {
				return true
			}
		}
	}
	return false
}

func (m IndexMemo) etagFor(watched map[string]bool) string {
	if len(m.Versions) != len(watched) {
		return ""
	}
	for name := range m.Versions {
		if !watched[name] {
			return ""
		}
	}
	return m.ETag
}

type ProbeResult struct {
	Changed bool     `json:"changed"`
	Reasons []string `json:"reasons"`
	Errors  []string `json:"errors"`
}

type prober struct {
	repository    string
	userAgent     string
	client        *http.Client
	listTags      func(repo string) (map[string]string, error)
	vendorRelease func(d policy.Distribution, l policy.Line, ifNoneMatch string) (VendorMemo, error)
}

const maxReasonsPerArch = 10

func cmdProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	var c commonFlags
	c.register(fs)
	stateDir := fs.String("state", "state", "release-state directory with java_<N>.json records")
	memoIn := fs.String("memo", "", "previous probe memo (missing file: record a baseline)")
	memoOut := fs.String("memo-out", "", "where to write the updated memo")
	repository := fs.String("repository", "https://packages.wolfi.dev/os", "APK repository whose indexes are probed")
	archs := fs.String("archs", "x86_64,aarch64", "architectures")
	userAgent := fs.String("user-agent", "ctyl-probe", "HTTP User-Agent")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *memoOut == "" {
		return errors.New("--memo-out is required")
	}
	p, err := policy.Load(filepath.Join(c.root, c.policyDir))
	if err != nil {
		return err
	}
	now, err := c.time()
	if err != nil {
		return err
	}
	memo, err := readProbeMemo(*memoIn)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	pr := prober{
		repository:    strings.TrimSuffix(*repository, "/"),
		userAgent:     *userAgent,
		client:        client,
		listTags:      lsRemoteTags,
		vendorRelease: fetchVendorRelease(client),
	}
	next, res := pr.probe(memo, p, now, *stateDir, splitList(*archs))
	if err := writeJSON(*memoOut, next); err != nil {
		return err
	}
	return writeJSON("", res)
}

func readProbeMemo(path string) (ProbeMemo, error) {
	m := ProbeMemo{Indexes: map[string]IndexMemo{}, UpstreamGA: map[string]string{}, Vendors: map[string]VendorMemo{}}
	if path == "" {
		return m, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if m.Indexes == nil {
		m.Indexes = map[string]IndexMemo{}
	}
	if m.UpstreamGA == nil {
		m.UpstreamGA = map[string]string{}
	}
	if m.Vendors == nil {
		m.Vendors = map[string]VendorMemo{}
	}
	return m, nil
}

func (pr prober) probe(prev ProbeMemo, p *policy.Policy, now time.Time, stateDir string, archs []string) (ProbeMemo, ProbeResult) {
	next := ProbeMemo{Indexes: map[string]IndexMemo{}, StateTags: map[string]bool{}, UpstreamGA: map[string]string{}, Vendors: map[string]VendorMemo{}}
	res := ProbeResult{Reasons: []string{}, Errors: []string{}}
	var lines []policy.Line
	states := map[string]State{}
	watched := map[string]map[string]bool{}
	for _, l := range p.Lines {
		if !l.Supported(now) {
			continue
		}
		lines = append(lines, l)
		st, err := readState(filepath.Join(stateDir, l.Tag+".json"))
		if err != nil {
			wasWatched := prev.watchedState(p, l)
			for key, release := range prev.Vendors {
				if strings.HasPrefix(key, l.Tag+"/") {
					next.Vendors[key] = release
					wasWatched = true
				}
			}
			if wasWatched {
				next.StateTags[l.Tag] = true
			}
			if wasWatched || !errors.Is(err, os.ErrNotExist) {
				res.Errors = append(res.Errors, err.Error())
			}
			continue
		}
		next.StateTags[l.Tag] = true
		states[l.Tag] = st
		for arch, pkgs := range st.Packages {
			if watched[arch] == nil {
				watched[arch] = map[string]bool{}
			}
			for _, nv := range pkgs {
				name, _, _ := strings.Cut(nv, "=")
				watched[arch][name] = true
			}
		}
	}

	if len(res.Errors) > 0 {
		next.Indexes = prev.Indexes
		archs = nil
	}
	for _, arch := range archs {
		old, seen := prev.Indexes[arch]
		cur, err := pr.fetchIndex(arch, old.etagFor(watched[arch]), watched[arch])
		switch {
		case err != nil:
			res.Errors = append(res.Errors, fmt.Sprintf("%s index: %v", arch, err))
			if seen {
				next.Indexes[arch] = old
			}
		case cur == nil:
			next.Indexes[arch] = old
		default:
			next.Indexes[arch] = *cur
			if seen {
				res.Reasons = append(res.Reasons, publishedVersions(arch, old.Versions, cur.Versions)...)
			}
		}
	}

	for _, l := range lines {
		old, seen := prev.UpstreamGA[l.Tag]
		tags, err := pr.listTags(l.UpstreamRepo)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s upstream tags: %v", l.Tag, err))
			if seen {
				next.UpstreamGA[l.Tag] = old
			}
			continue
		}
		ga, _ := evaluate.LatestGA(tags, l.UpstreamTagPattern)
		next.UpstreamGA[l.Tag] = ga
		if seen && ga != old {
			res.Reasons = append(res.Reasons, fmt.Sprintf("%s: upstream %s tagged", l.Tag, ga))
		}
	}

	for _, l := range lines {
		for _, name := range vendorsAffecting(p, states[l.Tag]) {
			key := l.Tag + "/" + name
			old, seen := prev.Vendors[key]
			cur, err := pr.vendorRelease(p.Distributions[name], l, old.ETag)
			switch {
			case errors.Is(err, vendor.ErrNotModified):
				next.Vendors[key] = old
			case err != nil:
				res.Errors = append(res.Errors, fmt.Sprintf("%s %s release: %v", l.Tag, name, err))
				if seen {
					next.Vendors[key] = old
				}
			default:
				next.Vendors[key] = cur
				if !seen {
					continue
				}
				switch evaluate.CompareVersions(cur.Version, old.Version) {
				case -1:
					next.Vendors[key] = old
				case 1:
					res.Reasons = append(res.Reasons, fmt.Sprintf("%s: %s %s released", l.Tag, name, cur.Version))
				}
			}
		}
	}
	res.Changed = len(res.Reasons) > 0
	return next, res
}

func vendorsAffecting(p *policy.Policy, st State) []string {
	if st.BehindUpstream || (st.Status != "" && st.Status != evaluate.StatusVerified) {
		return p.FallbackOrder
	}
	if d, ok := p.Distributions[st.Distribution]; ok && d.Kind != "wolfi" {
		return []string{d.Name}
	}
	return nil
}

func fetchVendorRelease(client *http.Client) func(policy.Distribution, policy.Line, string) (VendorMemo, error) {
	return func(d policy.Distribution, l policy.Line, ifNoneMatch string) (VendorMemo, error) {
		f := &vendor.Fetcher{Client: client, IfNoneMatch: ifNoneMatch}
		version, err := f.LatestVersion(d, l)
		return VendorMemo{ETag: f.ETag, Version: version}, err
	}
}

// fetchIndex returns nil when the index is unchanged since etag.
func (pr prober) fetchIndex(arch, etag string, watched map[string]bool) (*IndexMemo, error) {
	req, err := http.NewRequest(http.MethodGet, pr.repository+"/"+arch+"/APKINDEX.tar.gz", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", pr.userAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := pr.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		if etag == "" {
			return nil, fmt.Errorf("GET %s: unexpected 304 without a cached index", req.URL)
		}
		return nil, nil
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("GET %s: %s", req.URL, resp.Status)
	}
	versions, err := apkindex.Versions(io.LimitReader(resp.Body, 64<<20), watched)
	if err != nil {
		return nil, err
	}
	for name := range watched {
		if _, ok := versions[name]; !ok {
			versions[name] = []string{}
		}
	}
	return &IndexMemo{ETag: resp.Header.Get("ETag"), Versions: versions}, nil
}

// publishedVersions reports versions that appeared since the previous index.
// Removals are ignored: they are routine retention cleanup.
func publishedVersions(arch string, old, cur map[string][]string) []string {
	var added []string
	for name, versions := range cur {
		previous, watched := old[name]
		if !watched {
			continue
		}
		for _, v := range versions {
			if !slices.Contains(previous, v) {
				added = append(added, name+" "+v)
			}
		}
	}
	sort.Strings(added)
	if len(added) > maxReasonsPerArch {
		added = append(added[:maxReasonsPerArch], fmt.Sprintf("and %d more", len(added)-maxReasonsPerArch))
	}
	if len(added) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("Wolfi %s published %s", arch, strings.Join(added, ", "))}
}

func lsRemoteTags(repo string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-remote", "--tags", "--refs", repo)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-remote %s: %w", repo, err)
	}
	tags := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if commit, ref, ok := strings.Cut(line, "\t"); ok {
			tags[strings.TrimPrefix(ref, "refs/tags/")] = commit
		}
	}
	return tags, nil
}
