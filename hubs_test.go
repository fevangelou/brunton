package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestHubs(t *testing.T) {
	for _, h := range []string{"official", "google", "jetbrains", "brunton", "am"} {
		if !isValidHub(h) {
			t.Errorf("%s is not a hub", h)
		}
	}
	if _, _, ok := splitHubName("zed:zed"); ok {
		t.Error("zed is not a hub (yet)")
	}
	names := map[string]string{}
	for _, a := range loadBuiltinCatalogs() {
		names[a.Catalog+":"+a.Name] = a.Description
	}
	for _, want := range []string{"jetbrains:pycharm", "jetbrains:intellij-idea", "jetbrains:jetbrains-toolbox", "brunton:viber", "brunton:beeper", "google:flutter"} {
		if names[want] == "" {
			t.Errorf("no %s", want)
		}
	}
}

func TestCuratedEntriesWinOverTheFeed(t *testing.T) {
	apps := []catalogApp{{Name: "Viber", Catalog: "official"}, {Name: "viber", Catalog: "am"}, {Name: "viber", Catalog: "brunton"}, {Name: "pycharm", Catalog: "am"}, {Name: "pycharm", Catalog: "jetbrains"}}
	for name, want := range map[string]string{"viber": "brunton", "pycharm": "jetbrains"} {
		if a, _ := findCatalogAppIn(apps, name, ""); a.Catalog != want {
			t.Errorf("%s comes from %s, want %s", name, a.Catalog, want)
		}
	}
}

func TestJetBrainsResolver(t *testing.T) {
	arch := map[string]string{"amd64": "linux", "arm64": "linuxARM64"}[runtime.GOARCH]
	api := "https://data.services.jetbrains.com/products/releases?code=GO&latest=true&type=release"
	updateServer(t, map[string]string{
		api: `{"GO":[{"version":"2026.3.1","downloads":{"` + arch + `":{"link":"https://download.jetbrains.com/go/goland-2026.3.1.tar.gz","checksumLink":"https://download.jetbrains.com/go/goland-2026.3.1.tar.gz.sha256"}}}]}`,
		"https://download.jetbrains.com/go/goland-2026.3.1.tar.gz.sha256": "AFDB9C *goland-2026.3.1.tar.gz\n",
	}, new(int))
	rel, err := resolveBuiltin("jetbrains", "goland")
	if err != nil || rel.url != "https://download.jetbrains.com/go/goland-2026.3.1.tar.gz" || rel.version != "2026.3.1" || rel.sha256 != "afdb9c" {
		t.Errorf("got %+v, %v", rel, err)
	}
	// the checksum travels with the catalog entry, so installs and updates check it
	a, _ := findCatalogAppIn(loadBuiltinCatalogs(), "goland", "")
	if r, err := resolveCatalogApp(a); err != nil || r.Assets[0].SHA256 != "afdb9c" {
		t.Errorf("catalog asset %+v, %v", r, err)
	}
}

func TestBeeperVersionComesFromWhereTheLinkLeads(t *testing.T) {
	old := beeperLink
	t.Cleanup(func() { beeperLink = old })
	beeperLink = func() (string, error) { return "https://cdn.test/builds/Beeper-4.3.418-x86_64.AppImage", nil }
	rel, err := resolveBuiltin("brunton", "beeper")
	if err != nil || rel.version != "4.3.418" || !strings.HasSuffix(rel.url, ".AppImage") {
		t.Errorf("got %+v, %v", rel, err)
	}
}
