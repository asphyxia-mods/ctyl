package deploy

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	repo = "ghcr.io/example/ctyl"
	dOld = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	dNew = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// fakePanel simulates a panel daemon: start/stop take effect on the next
// State call, and a start can be made to crash.
type fakePanel struct {
	servers      []Server
	state        map[string]string
	pending      map[string]string
	images       map[string]string
	calls        []string
	crash        bool
	slowStop     bool
	backupErr    error
	duringBackup func()
	node         *fakeNode
}

func newFakePanel(servers ...Server) *fakePanel {
	p := &fakePanel{servers: servers, state: map[string]string{}, pending: map[string]string{}, images: map[string]string{}}
	for _, s := range servers {
		p.state[s.ID], p.images[s.ID] = "running", s.Image
	}
	return p
}

func (p *fakePanel) Name() string { return "fake" }
func (p *fakePanel) Servers() ([]Server, error) {
	out := append([]Server(nil), p.servers...)
	for i := range out {
		out[i].Image = p.images[out[i].ID]
	}
	return out, nil
}
func (p *fakePanel) SetImage(id, image string) error {
	p.calls = append(p.calls, "image "+image)
	p.images[id] = image
	return nil
}
func (p *fakePanel) Power(id, action string) error {
	p.calls = append(p.calls, action)
	switch action {
	case "stop":
		if !p.slowStop {
			p.pending[id] = "offline"
		}
	case "start":
		if p.crash && strings.Contains(p.images[id], dNew) || p.crash && !strings.Contains(p.images[id], "@") {
			p.pending[id] = "offline"
		} else {
			p.pending[id] = "running"
			if p.node != nil {
				_, _, d, _ := ParseRef(p.images[id])
				if d == "" {
					d = p.node.tagged
				}
				p.node.containers[id] = d
			}
		}
	case "kill":
		panic("rollouts must never kill a server")
	}
	return nil
}
func (p *fakePanel) State(id string) (string, error) {
	if s, ok := p.pending[id]; ok {
		p.state[id] = s
		delete(p.pending, id)
	}
	return p.state[id], nil
}
func (p *fakePanel) Backup(id, name string, _ time.Duration) error {
	p.calls = append(p.calls, "backup")
	if p.duringBackup != nil {
		p.duringBackup()
	}
	return p.backupErr
}

type fakeNode struct {
	containers      map[string]string
	tagged          string
	pullErr         error
	pullKeepsOldTag bool
}

func (n *fakeNode) Servers() ([]RunningServer, error) {
	var out []RunningServer
	for id, d := range n.containers {
		out = append(out, RunningServer{UUID: id, State: "running", RepoDigests: []string{repo + "@" + d}})
	}
	return out, nil
}
func (n *fakeNode) Pull(_, _, digest string) error {
	if n.pullErr != nil {
		return n.pullErr
	}
	if !n.pullKeepsOldTag {
		n.tagged = digest
	}
	return nil
}
func (n *fakeNode) ContainerDigest(uuid, _ string) (string, error) {
	d, ok := n.containers[uuid]
	if !ok {
		return "", fmt.Errorf("no container for server %s on this node", uuid)
	}
	return d, nil
}

func options(p *fakePanel, n *fakeNode) Options {
	o := Options{
		Panel: p, Repo: repo,
		Targets:     map[string]Target{"java_21": {Tag: "java_21", Digest: dNew, Status: "verified", Promoted: true, UpstreamGA: "jdk-21.0.13.1-ga", Runtime: "21.0.13.1+-wolfi-r0"}},
		History:     []HistoryRecord{{Tag: "java_21", Digest: dOld, Status: "verified", UpstreamGA: "jdk-21.0.13-ga", Runtime: "21.0.13+11-wolfi-r0"}},
		StopTimeout: time.Second, ReadyTimeout: time.Second,
		Now: time.Now,
	}
	if n != nil {
		o.Node = n
	}
	return o
}

func init() {
	pollInterval = time.Millisecond
	startGrace = 0
}

func TestPlanClassifiesServers(t *testing.T) {
	p := newFakePanel(
		Server{ID: "a", UUID: "a", Name: "pinned-old", Image: repo + ":java_21@" + dOld},
		Server{ID: "b", UUID: "b", Name: "pinned-new", Image: repo + ":java_21@" + dNew},
		Server{ID: "c", UUID: "c", Name: "tag-unknown", Image: repo + ":java_21"},
		Server{ID: "d", UUID: "d", Name: "other-image", Image: "ghcr.io/pterodactyl/yolks:java_21"},
		Server{ID: "e", UUID: "e", Name: "unrecorded", Image: repo + ":java_21@sha256:" + strings.Repeat("3", 64)},
	)
	items, err := Plan(options(p, nil))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Server.Name] = it.Kind
	}
	want := map[string]string{"pinned-old": KindJavaSecurity, "pinned-new": KindCurrent, "tag-unknown": KindUnknown, "unrecorded": KindSecurity}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: kind %q want %q", k, got[k], v)
		}
	}
	if _, ok := got["other-image"]; ok {
		t.Error("foreign image included")
	}
}

func TestPlanClassifiesByShippedJava(t *testing.T) {
	tests := []struct {
		name, prevGA, prevRuntime, want string
	}{
		{"lagging image built after the GA", "jdk-21.0.13.1-ga", "21.0.13+11-wolfi-r0", KindJavaSecurity},
		{"same Java, new package revision", "jdk-21.0.13-ga", "21.0.13.1+-wolfi-r1", KindMaintenance},
		{"Java version not recorded", "jdk-21.0.13.1-ga", "", KindSecurity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
			o := options(p, nil)
			o.History = []HistoryRecord{{Tag: "java_21", Digest: dOld, Status: "verified", UpstreamGA: tt.prevGA, Runtime: tt.prevRuntime}}
			items, _ := Plan(o)
			if items[0].Kind != tt.want {
				t.Errorf("kind %q want %q (%s)", items[0].Kind, tt.want, items[0].Reason)
			}
		})
	}
}

func TestPlanUsesNodeForMutableTags(t *testing.T) {
	p := newFakePanel(Server{ID: "c", UUID: "c", Name: "tag", Image: repo + ":java_21"})
	items, _ := Plan(options(p, &fakeNode{containers: map[string]string{"c": dOld}}))
	if items[0].Kind != KindJavaSecurity || items[0].CurrentDigest != dOld {
		t.Errorf("%+v", items[0])
	}
}

func TestPlanPrefersTheRunningContainerOverThePanelPin(t *testing.T) {
	tests := []struct {
		name, pin, running, want string
	}{
		{"pin moved ahead of a restart", dNew, dOld, KindJavaSecurity},
		{"restart would revert to an old pin", dOld, dNew, KindJavaSecurity},
		{"both current", dNew, dNew, KindCurrent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + tt.pin})
			o := options(p, &fakeNode{containers: map[string]string{"a": tt.running}})
			items, _ := Plan(o)
			if items[0].Kind != tt.want || !o.Wanted(items[0]) != (tt.want == KindCurrent) {
				t.Errorf("kind %q want %q (%s)", items[0].Kind, tt.want, items[0].Reason)
			}
		})
	}
}

func TestApplyRollsBackToTheRunningDigestWhenThePinWasMovedAhead(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dNew})
	p.crash = true
	n := &fakeNode{containers: map[string]string{"a": dOld}}
	p.node = n
	o := options(p, n)
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "rolled-back" || p.images["a"] != repo+":java_21@"+dOld || n.containers["a"] != dOld {
		t.Fatalf("%+v image=%s running=%s", r, p.images["a"], n.containers["a"])
	}
}

func TestNodeRolloutLeavesServersOnOtherNodesAlone(t *testing.T) {
	p := newFakePanel(
		Server{ID: "a", UUID: "a", Name: "local", Image: repo + ":java_21@" + dOld},
		Server{ID: "r", UUID: "r", Name: "remote", Image: repo + ":java_21@" + dOld},
	)
	n := &fakeNode{containers: map[string]string{"a": dOld}}
	p.node = n
	o := options(p, n)
	items, _ := Plan(o)
	kinds := map[string]string{}
	for _, it := range items {
		kinds[it.Server.Name] = it.Kind
		if it.Server.Name == "remote" && o.Wanted(it) {
			t.Error("remote server selected for a node rollout")
		}
	}
	if kinds["local"] != KindJavaSecurity || kinds["remote"] != KindOtherNode {
		t.Fatalf("kinds %v", kinds)
	}

	remote := Item{Server: p.servers[1], Tag: "java_21", Pinned: true, CurrentDigest: dOld, Target: o.Targets["java_21"], Kind: KindJavaSecurity}
	if r := Apply(o, remote); r.Outcome != "skipped" || len(p.calls) != 0 {
		t.Fatalf("%+v calls=%v", r, p.calls)
	}
}

func TestApplyPinnedSuccess(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	n := &fakeNode{containers: map[string]string{"a": dOld}}
	p.node = n
	o := options(p, n)
	o.Backup = true
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "updated" || r.Deployed != dNew {
		t.Fatalf("%+v", r)
	}
	if want := "backup stop image " + repo + ":java_21@" + dNew + " start"; strings.Join(p.calls, " ") != want {
		t.Errorf("calls %q want %q", p.calls, want)
	}
}

func TestApplyTagModePrePullsAndVerifies(t *testing.T) {
	p := newFakePanel(Server{ID: "c", UUID: "c", Name: "s", Image: repo + ":java_21"})
	n := &fakeNode{containers: map[string]string{"c": dOld}}
	p.node = n
	o := options(p, n)
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "updated" || n.tagged != dNew {
		t.Fatalf("%+v tagged=%s", r, n.tagged)
	}
}

func TestApplyWithoutRollbackStopsAServerOnTheWrongDigest(t *testing.T) {
	p := newFakePanel(Server{ID: "c", UUID: "c", Name: "s", Image: repo + ":java_21"})
	n := &fakeNode{containers: map[string]string{"c": dOld}, tagged: dOld, pullKeepsOldTag: true}
	p.node = n
	o := options(p, n)
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "failed" || !strings.Contains(r.Detail, "left stopped") || p.state["c"] != "offline" {
		t.Fatalf("%+v state=%s", r, p.state["c"])
	}
	if want := "stop start stop"; strings.Join(p.calls, " ") != want {
		t.Errorf("calls %q want %q", p.calls, want)
	}
}

func TestApplyRechecksWindowBeforeStopping(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	o := options(p, nil)
	o.Backup = true
	o.Window, _ = ParseWindow("04:00-06:00", time.UTC)
	clock := []time.Time{time.Date(2026, 11, 18, 5, 59, 0, 0, time.UTC)}
	o.Now = func() time.Time {
		now := clock[0]
		clock[0] = time.Date(2026, 11, 18, 6, 1, 0, 0, time.UTC)
		return now
	}
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "skipped" || strings.Join(p.calls, " ") != "backup" {
		t.Fatalf("%+v calls=%v", r, p.calls)
	}
}

func TestApplyRollsBackPinnedOnCrash(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	p.crash = true
	o := options(p, nil)
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "rolled-back" || p.images["a"] != repo+":java_21@"+dOld || p.state["a"] != "running" {
		t.Fatalf("%+v image=%s state=%s", r, p.images["a"], p.state["a"])
	}
}

func TestApplyNeverForcesAStop(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	p.slowStop = true
	o := options(p, nil)
	items, _ := Plan(o)
	r := Apply(o, items[0])
	if r.Outcome != "failed" || !strings.Contains(r.Detail, "not forcing a kill") {
		t.Fatalf("%+v", r)
	}
	for _, c := range p.calls {
		if c == "kill" || strings.HasPrefix(c, "image") {
			t.Errorf("unexpected call %s", c)
		}
	}
}

func TestApplyRefusesUnverifiedTargets(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	o := options(p, nil)
	o.Targets["java_21"] = Target{Tag: "java_21", Digest: dNew, Status: "vulnerable", Promoted: false}
	items, _ := Plan(o)
	if r := Apply(o, items[0]); r.Outcome != "skipped" || len(p.calls) != 0 {
		t.Fatalf("%+v %v", r, p.calls)
	}
}

func TestApplyStopsOnBackupOrPullFailureWithoutTouchingServer(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	p.backupErr = errors.New("disk full")
	o := options(p, nil)
	o.Backup = true
	items, _ := Plan(o)
	if r := Apply(o, items[0]); r.Outcome != "failed" || strings.Join(p.calls, " ") != "backup" {
		t.Fatalf("%+v %v", r, p.calls)
	}
	p2 := newFakePanel(Server{ID: "a", UUID: "a", Name: "s", Image: repo + ":java_21@" + dOld})
	o2 := options(p2, &fakeNode{pullErr: errors.New("unauthorized"), containers: map[string]string{"a": dOld}})
	items, _ = Plan(o2)
	if r := Apply(o2, items[0]); r.Outcome != "failed" || len(p2.calls) != 0 {
		t.Fatalf("%+v %v", r, p2.calls)
	}
}

func TestOnlySecurity(t *testing.T) {
	o := Options{OnlySecurity: true}
	if o.Wanted(Item{Kind: KindMaintenance}) || !o.Wanted(Item{Kind: KindJavaSecurity}) || o.Wanted(Item{Kind: KindCurrent}) {
		t.Error("OnlySecurity filter")
	}
}

func TestWindow(t *testing.T) {
	loc := time.UTC
	w, err := ParseWindow("Sat,Sun 23:00-02:00", loc)
	if err != nil {
		t.Fatal(err)
	}
	sat2330 := time.Date(2026, 11, 21, 23, 30, 0, 0, loc) // Saturday
	sun0130 := time.Date(2026, 11, 22, 1, 30, 0, 0, loc)  // Sunday, part of Saturday's window
	mon0130 := time.Date(2026, 11, 23, 1, 30, 0, 0, loc)  // Monday, part of Sunday's window
	tue0130 := time.Date(2026, 11, 24, 1, 30, 0, 0, loc)
	fri2330 := time.Date(2026, 11, 20, 23, 30, 0, 0, loc)
	for _, tc := range []struct {
		t    time.Time
		want bool
	}{{sat2330, true}, {sun0130, true}, {mon0130, true}, {tue0130, false}, {fri2330, false}} {
		if got := w.Contains(tc.t); got != tc.want {
			t.Errorf("%s: %v want %v", tc.t.Format(time.RFC1123), got, tc.want)
		}
	}
	daily, _ := ParseWindow("04:00-06:00", loc)
	if !daily.Contains(time.Date(2026, 11, 18, 4, 0, 0, 0, loc)) || daily.Contains(time.Date(2026, 11, 18, 6, 0, 0, 0, loc)) {
		t.Error("daily window bounds")
	}
	if _, err := ParseWindow("Funday 04:00-06:00", loc); err == nil {
		t.Error("bad day accepted")
	}
	for _, bad := range []string{"-1:00-06:00", "04:00-24:59", "04:00-06:00extra", "04:00-04:00"} {
		if _, err := ParseWindow(bad, loc); err == nil {
			t.Errorf("invalid window %q accepted", bad)
		}
	}
}

func TestParseRef(t *testing.T) {
	r, tag, d, ok := ParseRef(repo + ":java_21@" + dNew)
	if !ok || r != repo || tag != "java_21" || d != dNew {
		t.Errorf("%s %s %s %v", r, tag, d, ok)
	}
	if r, tag, _, _ := ParseRef("localhost:5000/ctyl:java_17"); r != "localhost:5000/ctyl" || tag != "java_17" {
		t.Errorf("registry with port: %s %s", r, tag)
	}
}

func TestApplyCorrectsStalePinWithoutRestarting(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21@" + dOld})
	n := &fakeNode{containers: map[string]string{"a": dNew}}
	p.node, p.crash = n, true
	o := options(p, n)
	items, err := Plan(o)
	if err != nil {
		t.Fatal(err)
	}
	it := items[0]
	if it.CurrentDigest != dNew || it.PinnedDigest != dOld || !o.Wanted(it) {
		t.Fatalf("incorrect plan: %+v", it)
	}
	r := Apply(o, it)
	if r.Outcome != "updated" || r.Deployed != dNew || strings.Join(p.calls, " ") != "image "+repo+":java_21@"+dNew {
		t.Fatalf("%+v calls=%v", r, p.calls)
	}
}

func TestApplySkipsWhenRunningDigestChangedAfterPlanning(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21@" + dOld})
	n := &fakeNode{containers: map[string]string{"a": dNew}}
	o := options(p, n)
	items, err := Plan(o)
	if err != nil {
		t.Fatal(err)
	}
	n.containers["a"] = dOld
	r := Apply(o, items[0])
	if r.Outcome != "skipped" || len(p.calls) > 0 || n.tagged != "" {
		t.Fatalf("acted on a stale plan: %+v calls=%v", r, p.calls)
	}
}

func TestApplyLeavesInactiveServersAlone(t *testing.T) {
	for _, state := range []string{"offline", "stopping", "starting", "running"} {
		t.Run(state, func(t *testing.T) {
			p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21@" + dOld})
			p.state["a"] = state
			p.duringBackup = func() { p.state["a"] = "offline" }
			n := &fakeNode{containers: map[string]string{"a": dOld}}
			o := options(p, n)
			o.Backup = true
			items, _ := Plan(o)
			r := Apply(o, items[0])
			if r.Outcome != "skipped" {
				t.Fatalf("%+v", r)
			}
			if state == "running" {
				if strings.Join(p.calls, " ") != "backup" || p.state["a"] != "offline" {
					t.Fatalf("server restarted after going offline: %v", p.calls)
				}
			} else if len(p.calls) > 0 || n.tagged != "" || p.state["a"] != state {
				t.Fatalf("server touched: calls=%v tag=%s", p.calls, n.tagged)
			}
		})
	}
}

func TestPlanBlocksUnverifiedReleaseEvenWhenDigestMatches(t *testing.T) {
	for _, status := range []string{"vulnerable", "unsupported", "awaiting-verification", "verified"} {
		t.Run(status, func(t *testing.T) {
			p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21@" + dNew})
			o := options(p, nil)
			o.Targets["java_21"] = Target{Tag: "java_21", Digest: dNew, Status: status, Promoted: status != "verified"}
			items, _ := Plan(o)
			it := items[0]
			if it.Kind != KindBlocked || o.Wanted(it) || !strings.Contains(it.Reason, status) {
				t.Fatalf("incorrect plan: %+v", it)
			}
		})
	}
}

func TestApplyRechecksDigestAfterBackup(t *testing.T) {
	p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21"})
	n := &fakeNode{containers: map[string]string{"a": dOld}}
	p.node = n
	o := options(p, n)
	p.duringBackup = func() { n.containers["a"] = dNew }
	o.Backup = true
	items, err := Plan(o)
	if err != nil {
		t.Fatal(err)
	}
	result := Apply(o, items[0])
	if result.Outcome != "skipped" || len(p.calls) != 1 || p.calls[0] != "backup" {
		t.Fatalf("already updated during backup, actions %v, result %s", p.calls, result.Detail)
	}
}

func TestApplySkipsWhenPanelImageChangedAfterPlanning(t *testing.T) {
	for _, test := range []string{"panel-only", "pin correction", "during backup", "server replaced"} {
		t.Run(test, func(t *testing.T) {
			p := newFakePanel(Server{ID: "a", UUID: "a", Image: repo + ":java_21@" + dOld})
			o := options(p, nil)
			if test == "pin correction" {
				o.Node = &fakeNode{containers: map[string]string{"a": dNew}}
			}
			items, err := Plan(o)
			if err != nil {
				t.Fatal(err)
			}
			changeImage := func() { p.images["a"] = repo + ":java_25" }
			var want string
			switch test {
			case "during backup":
				o.Backup = true
				p.duringBackup = changeImage
				want = "backup"
			case "server replaced":
				p.servers[0].UUID = "replacement"
			default:
				changeImage()
			}
			result := Apply(o, items[0])
			if result.Outcome != "skipped" || strings.Join(p.calls, " ") != want {
				t.Fatalf("actions %v, result %s", p.calls, result.Detail)
			}
		})
	}
}
