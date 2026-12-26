package scan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	fennecReleases = "https://github.com/southsala/fennec/releases"
	fennecAPI      = "https://api.github.com/repos/southsala/fennec/releases/latest"
)

var appVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})(\.(0|[1-9][0-9]{0,8})){2}$`)

type AppRelease struct {
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Available bool   `json:"available"`
}

// CheckAppUpdate only reads public release metadata. The client never receives
// an executable, download URL, or token from the release response.
func CheckAppUpdate(ctx context.Context, current string) (AppRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return checkAppRelease(ctx, http.DefaultTransport, current)
}

func checkAppRelease(ctx context.Context, transport http.RoundTripper, current string) (AppRelease, error) {
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if !appVersion.MatchString(current) {
		return AppRelease{}, errors.New("无法识别当前版本")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fennecAPI, nil)
	if err != nil {
		return AppRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Fennec")
	res, err := client.Do(req)
	if err != nil {
		return AppRelease{}, err
	}
	defer res.Body.Close()
	var release struct {
		Tag        string `json:"tag_name"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	switch res.StatusCode {
	case http.StatusNotFound:
		return AppRelease{}, nil // The repository has no stable release yet.
	case http.StatusForbidden, http.StatusTooManyRequests:
		release.Tag, err = latestAppTag(ctx, client)
		if err != nil || release.Tag == "" {
			return AppRelease{}, err
		}
	case http.StatusOK:
		const limit = 512 << 10
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil || len(data) > limit || json.Unmarshal(data, &release) != nil {
			return AppRelease{}, errors.New("无法解析 GitHub 发布信息")
		}
		if release.Draft || release.Prerelease {
			return AppRelease{}, nil
		}
	default:
		return AppRelease{}, errors.New("无法获取 GitHub 发布信息")
	}
	version, ok := strings.CutPrefix(release.Tag, "v")
	if !ok || !appVersion.MatchString(version) {
		return AppRelease{}, errors.New("无法识别稳定版发布标签")
	}
	result := AppRelease{Version: version, Available: newer(version, current)}
	if result.Available {
		notes := []rune(strings.TrimSpace(release.Body))
		if len(notes) > 4000 {
			notes = append(notes[:4000], '…')
		}
		result.Notes = string(notes)
	}
	return result, nil
}

// The public API quota is shared by all users behind the same IP address.
// Read GitHub's latest-release redirect without following it or parsing HTML.
func latestAppTag(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fennecReleases+"/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Fennec")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	location, err := res.Location()
	if err != nil || res.StatusCode < 300 || res.StatusCode >= 400 {
		return "", errors.New("无法获取 GitHub 发布信息")
	}
	if location.String() == fennecReleases {
		return "", nil
	}
	tag, ok := strings.CutPrefix(location.String(), fennecReleases+"/tag/")
	if !ok || tag == "" {
		return "", errors.New("无法识别稳定版发布标签")
	}
	return tag, nil
}
