//go:build unix

package gitcache

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestCancelStopsGitTransport(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "http")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	disconnected := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
		close(disconnected)
	}))
	defer srv.Close()
	defer srv.CloseClientConnections()

	cmd := CommandContext(ctx, "-c", "http.proxy=", "ls-remote", "--tags", "--refs", srv.URL)
	done := make(chan error, 1)
	go func() {
		_, err := cmd.Output()
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || ctx.Err() != context.Canceled {
			t.Fatalf("expected cancellation during HTTP request, got %v (context: %v)", err, ctx.Err())
		}
	case <-time.After(7 * time.Second):
		t.Fatal("git output remained blocked after cancellation")
	}
	select {
	case <-disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("git transport survived cancellation")
	}
}
