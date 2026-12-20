package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var stableVersion = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,9}){1,3}$`)
var scoopVersion = regexp.MustCompile(`(?m)^## \[v([0-9.]+)\]`)
var rustupVersion = regexp.MustCompile(`(?m)^version\s*=\s*"([0-9.]+)"`)

func newer(candidate, installed string) bool {
	if !stableVersion.MatchString(candidate) || !stableVersion.MatchString(installed) {
		return false
	}
	parts := func(s string) (v [4]int) {
		for i, p := range strings.Split(s, ".") {
			v[i], _ = strconv.Atoi(p)
		}
		return
	}
	a, b := parts(candidate), parts(installed)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

const (
	scoopFeed  = "https://raw.githubusercontent.com/ScoopInstaller/Scoop/master/CHANGELOG.md"
	pipFeed    = "https://pypi.org/pypi/pip/json"
	rustupFeed = "https://static.rust-lang.org/rustup/release-stable.toml"
)

var releases = http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 3 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
		return http.ErrUseLastResponse
	}
	return nil
}}

// Fetch metadata only. Release URLs and response bodies are never executed.
func latestRelease(ctx context.Context, feed string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Fennec/0.1")
	res, err := releases.Do(req)
	if err != nil {
		return "", errors.New("无法连接版本源，请检查网络后重试")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("版本源返回 HTTP %d", res.StatusCode)
	}
	if strings.HasPrefix(feed, "https://github.com/") {
		prefix := strings.TrimSuffix(req.URL.Path, "latest") + "tag/"
		if tag, ok := strings.CutPrefix(res.Request.URL.Path, prefix); ok {
			return strings.TrimPrefix(strings.TrimPrefix(tag, "bun-"), "v"), nil
		}
		return "", errors.New("无法识别稳定版发布标签")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	return parseRelease(feed, data)
}

func parseRelease(feed string, data []byte) (string, error) {
	if feed == scoopFeed || feed == rustupFeed {
		pattern := scoopVersion
		if feed == rustupFeed {
			pattern = rustupVersion
		}
		if match := pattern.FindSubmatch(data); len(match) == 2 {
			return string(match[1]), nil
		}
	} else {
		var release struct {
			Version string
			Info    struct{ Version string }
		}
		if json.Unmarshal(data, &release) == nil {
			if feed == pipFeed {
				return release.Info.Version, nil
			}
			return release.Version, nil
		}
	}
	return "", errors.New("无法解析版本信息")
}
