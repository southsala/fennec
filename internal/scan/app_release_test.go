package scan

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type appTransport func(*http.Request) (*http.Response, error)

func (f appTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCheckAppRelease(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		data   string
		want   AppRelease
		failed bool
	}{
		{"first release pending", 404, "", AppRelease{}, false},
		{"same version", 200, `{"tag_name":"v1.9.2"}`, AppRelease{Version: "1.9.2"}, false},
		{"older release", 200, `{"tag_name":"v1.8.99"}`, AppRelease{Version: "1.8.99"}, false},
		{"numeric compare", 200, `{"tag_name":"v1.10.0","body":"  Changes\n","html_url":"https://example.org"}`, AppRelease{Version: "1.10.0", Available: true, Notes: "Changes"}, false},
		{"draft", 200, `{"tag_name":"v2.0.0","draft":true}`, AppRelease{}, false},
		{"preview", 200, `{"tag_name":"v2.0.0-rc.1","prerelease":true}`, AppRelease{}, false},
		{"unexpected tag", 200, `{"tag_name":"v2.0.0/../evil"}`, AppRelease{}, true},
		{"malformed", 200, "{", AppRelease{}, true},
		{"large", 200, `{"tag_name":"v2.0.0"}` + strings.Repeat(" ", 512<<10), AppRelease{}, true},
		{"unavailable", 503, "", AppRelease{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := appTransport(func(req *http.Request) (*http.Response, error) {
				if req.Method != "GET" || req.URL.String() != fennecAPI || req.Header.Get("Authorization") != "" {
					t.Fatal("unexpected request", req)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.data))}, nil
			})
			got, err := checkAppRelease(t.Context(), transport, "1.9.2")
			if (err != nil) != tc.failed || got != tc.want {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestAppReleaseQuotaFallback(t *testing.T) {
	for _, tc := range []struct {
		status int
		target string
		want   AppRelease
		failed bool
	}{
		{403, fennecReleases, AppRelease{}, false},
		{429, fennecReleases + "/tag/v0.2.0", AppRelease{Version: "0.2.0", Available: true}, false},
		{403, fennecReleases + "/tag/v0.2.0-beta", AppRelease{}, true},
		{403, "https://example.org/tag/v0.2.0", AppRelease{}, true},
		{429, "https://github.com/other/app/releases/tag/v0.2.0", AppRelease{}, true},
	} {
		requests := 0
		transport := appTransport(func(req *http.Request) (*http.Response, error) {
			requests++
			if requests == 1 && req.URL.String() == fennecAPI {
				return &http.Response{StatusCode: tc.status}, nil
			}
			if requests != 2 || req.Method != "HEAD" || req.URL.String() != fennecReleases+"/latest" {
				t.Fatal("unexpected redirect", req)
			}
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {tc.target}}}, nil
		})
		got, err := checkAppRelease(t.Context(), transport, "0.1.0")
		if requests != 2 || (err != nil) != tc.failed || got != tc.want {
			t.Fatalf("%s: got %+v, %v", tc.target, got, err)
		}
	}
}

func TestAppReleaseCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CheckAppUpdate(ctx, "1.0.0"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
