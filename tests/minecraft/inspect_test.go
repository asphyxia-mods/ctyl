package minecraft

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerFilter(t *testing.T) {
	for _, pattern := range []string{"^java_21/(vanilla|paper)", "^java_25/velocity-", "."} {
		if _, err := serverFilter(pattern); err != nil {
			t.Error(err)
		}
	}
	if _, err := serverFilter("^java_99/"); err == nil {
		t.Fatal("accepted a filter matching no tests")
	}
}

type imageResponse struct {
	code int
	body string
}

func (r imageResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := httptest.NewRecorder()
	resp.WriteHeader(r.code)
	fmt.Fprint(resp, r.body)
	return resp.Result(), nil
}

func TestInspectImage(t *testing.T) {
	for _, tt := range []struct {
		name         string
		response     imageResponse
		allowMissing bool
		want         string
		wantError    bool
	}{
		{"available", imageResponse{200, `{"Architecture":"arm64"}`}, false, "arm64", false},
		{"optional local image", imageResponse{404, ""}, true, "", false},
		{"required image", imageResponse{404, ""}, false, "", true},
		{"Docker failure", imageResponse{500, ""}, true, "", true},
		{"invalid Docker response", imageResponse{200, "{"}, true, "", true},
		{"no architecture", imageResponse{200, "{}"}, false, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := inspectImage(&http.Client{Transport: tt.response}, "ctyl:java_21-arm64", tt.allowMissing)
			if got != tt.want || (err != nil) != tt.wantError {
				t.Fatalf("got architecture=%q, err=%v", got, err)
			}
		})
	}
}
