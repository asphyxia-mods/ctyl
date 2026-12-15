package deploy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOnlyRunningContainersEstablishLocality(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.45/containers/json":
			if r.URL.Query().Get("all") == "1" || !strings.Contains(r.URL.Query().Get("filters"), `"status":["running"]`) {
				t.Errorf("expected a running container filter, got %s", r.URL)
			}
			fmt.Fprint(w, `[
				{"Id":"exited","Names":["/a"],"ImageID":"img","State":"exited"},
				{"Id":"paused","Names":["/b"],"ImageID":"img","State":"paused"},
				{"Id":"stopped","Names":["/c"],"ImageID":"img","State":"running"},
				{"Id":"active","Names":["/d"],"ImageID":"img","State":"running"}
			]`)
		case "/v1.45/containers/stopped/json":
			fmt.Fprint(w, `{"State":{"Status":"exited"}}`)
		case "/v1.45/containers/active/json":
			fmt.Fprintf(w, `{"Config":{"Image":"%s:java_21"},"State":{"Status":"running"}}`, repo)
		case "/v1.45/images/img/json":
			fmt.Fprintf(w, `{"RepoDigests":["%s@%s"]}`, repo, dOld)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer srv.Close()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	n := &Node{http: &http.Client{Transport: transport, Timeout: 5 * time.Second}}
	servers, err := n.Servers()
	if err != nil || len(servers) != 1 || servers[0].UUID != "d" {
		t.Fatalf("running servers %v, err=%v", servers, err)
	}
	for _, id := range []string{"a", "b", "c"} {
		if digest, err := n.ContainerDigest(id, repo); err == nil || digest != "" {
			t.Errorf("verified inactive container %s as running %s", id, digest)
		}
	}
	if digest, err := n.ContainerDigest("d", repo); err != nil || digest != dOld {
		t.Errorf("active container digest=%s, err=%v", digest, err)
	}
}

func TestNodeSkipsVanishedContainerAndParsesPullNDJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.45/containers/json":
			fmt.Fprint(w, `[
				{"Id":"gone","Names":["/gone"],"ImageID":"img","State":"running"},
				{"Id":"live","Names":["/live"],"ImageID":"img","State":"running"}
			]`)
		case "/v1.45/containers/gone/json":
			http.NotFound(w, r)
		case "/v1.45/containers/live/json":
			fmt.Fprintf(w, `{"Config":{"Image":"%s:java_21"},"State":{"Status":"running"}}`, repo)
		case "/v1.45/images/img/json":
			fmt.Fprintf(w, `{"RepoDigests":["%s@%s"]}`, repo, dOld)
		case "/v1.45/images/create":
			if r.URL.Query().Get("tag") == dNew {
				fmt.Fprintln(w, `{"status":"Pulling from repo","id":"error-tag-not-an-error"}`)
				fmt.Fprintln(w, `{"status":"Status: Downloaded newer image"}`)
				return
			}
			fmt.Fprintln(w, `{"errorDetail":{"message":"unauthorized"},"error":"unauthorized"}`)
		default:
			if strings.HasSuffix(r.URL.Path, "/tag") {
				w.WriteHeader(http.StatusCreated)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	n := &Node{http: &http.Client{Transport: transport, Timeout: 5 * time.Second}}
	servers, err := n.Servers()
	if err != nil || len(servers) != 1 || servers[0].UUID != "live" {
		t.Fatalf("vanished container failed Servers: %v %+v", err, servers)
	}
	if err := n.Pull(repo, "java_21", dNew); err != nil {
		t.Fatalf("clean pull failed: %v", err)
	}
	if err := n.Pull(repo, "java_21", dOld); err == nil || !strings.Contains(err.Error(), "unauthorized") {
		t.Fatalf("error pull succeeded: %v", err)
	}
}
