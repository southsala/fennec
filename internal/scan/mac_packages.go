package scan

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// A Cask can share a token with a formula. Keep existing formula IDs stable.
const caskPrefix = "cask:"

var brewName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9+_.-]*(@[a-zA-Z0-9][a-zA-Z0-9+_.-]*)?$")
var masID = regexp.MustCompile("^[1-9][0-9]{0,17}$")

func brewTarget(id string) (flag, name string) {
	if token, ok := strings.CutPrefix(id, caskPrefix); ok {
		return "--cask", token
	}
	return "--formula", id
}

func brewCommand(action, id string) string {
	flag, name := brewTarget(id)
	return "brew " + action + " " + flag + " " + name
}

func brewInstalled(raw string) ([]PackageEntry, error) {
	var data struct {
		Formulae []struct {
			Name, Desc, Homepage string
			Installed            []struct{ Version string }
		}
		Casks []struct {
			Token, Desc, Homepage, Installed string
			Name                             []string
		}
	}
	if json.Unmarshal([]byte(raw), &data) != nil || data.Formulae == nil || data.Casks == nil {
		return nil, errPackageFormat
	}
	items := []PackageEntry{}
	for _, f := range data.Formulae {
		for _, keg := range f.Installed {
			items = append(items, PackageEntry{ID: f.Name, Name: f.Name, Version: keg.Version, Description: f.Desc, Homepage: webLink(f.Homepage)})
		}
	}
	for _, c := range data.Casks {
		name := c.Token
		if len(c.Name) > 0 && c.Name[0] != "" {
			name = c.Name[0]
		}
		items = append(items, PackageEntry{ID: caskPrefix + c.Token, Name: name, Version: c.Installed, Description: c.Desc, Homepage: webLink(c.Homepage)})
	}
	return items, nil
}

// mas 7 emits a stream of JSON objects, not an array.
type storeApp struct {
	AdamID                                                json.Number
	Name, Version, NewVersion, Path                       string
	DeveloperName, Description, FormattedPrice, SellerURL string
}

func storeApps(raw string) ([]storeApp, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	apps := []storeApp{}
	for {
		var app storeApp
		if err := dec.Decode(&app); err == io.EOF {
			return apps, nil
		} else if err != nil || !masID.MatchString(app.AdamID.String()) {
			return nil, errPackageFormat
		}
		apps = append(apps, app)
	}
}

func masInstalled(raw string) ([]PackageEntry, error) {
	apps, err := storeApps(raw)
	if err != nil {
		return nil, err
	}
	items := make([]PackageEntry, 0, len(apps))
	for _, app := range apps {
		id := app.AdamID.String()
		if app.Name == "" {
			app.Name = id
		}
		items = append(items, PackageEntry{ID: id, Name: app.Name, Version: app.Version, Location: app.Path})
	}
	return items, nil
}
