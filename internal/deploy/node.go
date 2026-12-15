package deploy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type dockerStatusError struct {
	statusCode int
	msg        string
}

func (e *dockerStatusError) Error() string { return e.msg }

// Node talks to the Docker daemon on a panel node (Wings host) to see which
// image digest each server container actually runs.
type Node struct{ http *http.Client }

func NewNode() *Node {
	sock := "/var/run/docker.sock"
	if h := os.Getenv("DOCKER_HOST"); strings.HasPrefix(h, "unix://") {
		sock = strings.TrimPrefix(h, "unix://")
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}
	return &Node{http: &http.Client{Transport: &http.Transport{DialContext: dial}, Timeout: 20 * time.Minute}}
}

func (n *Node) get(path string, q url.Values, out any) error {
	u := "http://docker/v1.45" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	resp, err := n.http.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &dockerStatusError{statusCode: resp.StatusCode, msg: fmt.Sprintf("docker GET %s: %s %s", path, resp.Status, b)}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// RunningServer is a panel-managed server container on this node.
type RunningServer struct {
	UUID          string   `json:"uuid"`
	ConfiguredRef string   `json:"configured_image"`
	ImageID       string   `json:"image_id"`
	RepoDigests   []string `json:"repo_digests"`
	State         string   `json:"state"`
	Java          string   `json:"java,omitempty"`
}

// Digest returns the repository digest of the running image for repo.
func (r RunningServer) Digest(repo string) string {
	for _, d := range r.RepoDigests {
		if strings.HasPrefix(d, repo+"@") {
			return strings.TrimPrefix(d, repo+"@")
		}
	}
	return ""
}

// Servers lists running server-process containers (both Pterodactyl Wings and
// Calagopus Wings label them ContainerType=server_process).
func (n *Node) Servers() ([]RunningServer, error) {
	return n.runningServers("")
}

func (n *Node) runningServers(uuid string) ([]RunningServer, error) {
	var list []struct {
		ID, Image, ImageID, State string
		Names                     []string
	}
	filters, _ := json.Marshal(map[string][]string{"label": {"ContainerType=server_process"}, "status": {"running"}})
	if err := n.get("/containers/json", url.Values{"filters": {string(filters)}}, &list); err != nil {
		return nil, err
	}
	var out []RunningServer
	for _, c := range list {
		if c.State != "running" || len(c.Names) == 0 {
			continue
		}
		id := strings.TrimPrefix(c.Names[0], "/")
		if id == "" || (uuid != "" && id != uuid) {
			continue
		}
		rs := RunningServer{UUID: id, ConfiguredRef: c.Image, ImageID: c.ImageID, State: c.State}
		// The list reports an image ID once the tag has moved on; the
		// container's own config keeps the reference it was created from.
		var ins struct {
			Config struct{ Image string }
			State  struct{ Status string }
		}
		if err := n.get("/containers/"+c.ID+"/json", nil, &ins); err != nil {
			var statusErr *dockerStatusError
			if errors.As(err, &statusErr) && statusErr.statusCode == http.StatusNotFound {
				continue
			}
			return nil, err
		}
		if ins.State.Status != "running" {
			continue
		}
		if ins.Config.Image != "" {
			rs.ConfiguredRef = ins.Config.Image
		}
		var img struct {
			RepoDigests []string
			Config      struct{ Env []string }
		}
		if err := n.get("/images/"+c.ImageID+"/json", nil, &img); err == nil {
			rs.RepoDigests = img.RepoDigests
			for _, kv := range img.Config.Env {
				if v, ok := strings.CutPrefix(kv, "CTYL_IMAGE="); ok {
					rs.Java = v
				}
			}
		}
		out = append(out, rs)
	}
	return out, nil
}

// Pull fetches repo@digest and points tag at it locally, so the panel daemon
// starts the verified image even if its own pull is skipped (Calagopus pull
// cache) or fails (both daemons then fall back to the local tag).
func (n *Node) Pull(repo, tag, digest string) error {
	q := url.Values{"fromImage": {repo}, "tag": {digest}}
	req, _ := http.NewRequest(http.MethodPost, "http://docker/v1.45/images/create?"+q.Encode(), nil)
	resp, err := n.http.Do(req)
	if err != nil {
		return err
	}
	err = checkPullResponse(resp)
	resp.Body.Close()
	if err != nil {
		return fmt.Errorf("pull %s@%s: %w", repo, digest, err)
	}
	q = url.Values{"repo": {repo}, "tag": {tag}}
	req, _ = http.NewRequest(http.MethodPost, "http://docker/v1.45/images/"+url.PathEscape(repo+"@"+digest)+"/tag?"+q.Encode(), nil)
	resp, err = n.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("tag %s:%s: %s", repo, tag, resp.Status)
	}
	return nil
}

// ContainerDigest reports the repository digest the server's current
// container was created from.
func (n *Node) ContainerDigest(uuid, repo string) (string, error) {
	servers, err := n.runningServers(uuid)
	if err != nil {
		return "", err
	}
	for _, s := range servers {
		if s.UUID == uuid {
			return s.Digest(repo), nil
		}
	}
	return "", fmt.Errorf("no running container for server %s on this node", uuid)
}

func checkPullResponse(resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if err != nil {
			return fmt.Errorf("%s: %w", resp.Status, err)
		}
		return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(body))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	seenEvent := false
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if line[0] != '{' {
			return errors.New("expected a Docker pull event object")
		}
		var event struct {
			Error       string `json:"error"`
			ErrorDetail struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			return fmt.Errorf("invalid Docker pull event: %w", err)
		}
		if event.Error != "" {
			return errors.New(event.Error)
		}
		if event.ErrorDetail.Message != "" {
			return errors.New(event.ErrorDetail.Message)
		}
		seenEvent = true
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("reading Docker pull stream: %w", err)
	}
	if !seenEvent {
		return errors.New("empty Docker pull stream")
	}
	return nil
}
