package main

// Files Brunton cannot install (.deb, .rpm, web pages, …): recognise them,
// ideally before downloading, and point to what does work on this system.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const supportedFormats = "AppImage, tar.gz, tar.xz and zip files"

type foreignFormat struct {
	kind     string
	suffixes []string
	what     string      // "%s is …"
	install  [][2]string // tool that must exist → command, with %s for the file
	store    bool        // the system's app store is a sensible alternative
	advice   string      // extra hint
}

var foreignFormats = []foreignFormat{
	{kind: "arch", suffixes: []string{".pkg.tar.zst", ".pkg.tar.xz", ".pkg.tar.gz"}, what: "a package for the Arch family", store: true,
		install: [][2]string{{"pacman", "sudo pacman -U %s"}}},
	{kind: "deb", suffixes: []string{".deb"}, what: "a package for the Debian family (.deb)", store: true,
		install: [][2]string{{"apt", "sudo apt install %s"}}},
	{kind: "rpm", suffixes: []string{".rpm"}, what: "a package for the Fedora, RHEL and openSUSE families (.rpm)", store: true,
		install: [][2]string{{"zypper", "sudo zypper install %s"}, {"dnf", "sudo dnf install %s"}}},
	{kind: "flatpak", suffixes: []string{".flatpakref", ".flatpak"}, what: "a Flatpak", store: true,
		install: [][2]string{{"flatpak", "flatpak install --user %s"}}},
	{kind: "snap", suffixes: []string{".snap"}, what: "a Snap package", store: true,
		advice: "Snaps are best installed from the Snap Store: https://snapcraft.io/store"},
	{kind: "windows", suffixes: []string{".exe", ".msi", ".msix", ".appx"}, what: "a Windows program", store: true,
		advice: "Look for a Linux version on the same page."},
	{kind: "mac", suffixes: []string{".dmg", ".pkg"}, what: "a macOS app", store: true,
		advice: "Look for a Linux version on the same page."},
	{kind: "android", suffixes: []string{".apk", ".aab", ".xapk"}, what: "an Android app"},
	{kind: "java", suffixes: []string{".jar"}, what: "a Java program", install: [][2]string{{"java", "java -jar %s"}}},
	{kind: "script", suffixes: []string{".sh", ".run", ".bin"}, what: "an installer script",
		advice: "Scripts like this can change anything in your account, so Brunton does not run them. Read it first if you want to run it yourself."},
	{kind: "archive", suffixes: []string{".tar.bz2", ".tbz2", ".tar.zst", ".7z", ".rar", ".tar"}, what: "an archive type Brunton cannot unpack",
		advice: "Look for a tar.gz, tar.xz or zip on the same page."},
	{kind: "disk", suffixes: []string{".iso", ".img"}, what: "a disk image"},
	{kind: "web", what: "a web page, not a download",
		advice: "Open it in your browser, find the download button for Linux, and copy that button's link instead."},
}

func foreignOf(kind string) *foreignFormat {
	for i := range foreignFormats {
		if foreignFormats[i].kind == kind {
			return &foreignFormats[i]
		}
	}
	return nil
}

func foreignByName(name string) *foreignFormat {
	name = strings.ToLower(name)
	for i := range foreignFormats {
		for _, suffix := range foreignFormats[i].suffixes {
			if strings.HasSuffix(name, suffix) {
				return &foreignFormats[i]
			}
		}
	}
	return nil
}

func looksLikeHTML(head []byte) bool {
	text := bytes.ToLower(bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))))
	return bytes.HasPrefix(text, []byte("<!doctype html")) || bytes.HasPrefix(text, []byte("<html")) || bytes.HasPrefix(text, []byte("<head"))
}

func foreignByContent(path string) *foreignFormat {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, []byte("!<arch>\ndebian-binary")):
		return foreignOf("deb")
	case bytes.HasPrefix(head, []byte{0xed, 0xab, 0xee, 0xdb}):
		return foreignOf("rpm")
	case bytes.HasPrefix(head, []byte("hsqs")):
		return foreignOf("snap")
	case bytes.HasPrefix(head, []byte("MZ")):
		return foreignOf("windows")
	case looksLikeHTML(head):
		return foreignOf("web")
	case bytes.HasPrefix(head, []byte("#!")):
		return foreignOf("script")
	}
	return nil
}

// unsupportedFile is the machine-readable side of the error, for the web UI.
type unsupportedFile struct {
	Type   string   `json:"type"`
	File   string   `json:"file"`
	What   string   `json:"what"`
	Advice []string `json:"advice"`
	Store  string   `json:"store,omitempty"`  // name of the system's app store
	Search string   `json:"search,omitempty"` // likely app name, to try in the catalogs
}

var (
	safeFileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*$`)
	archWord     = regexp.MustCompile(`(?i)^(x86|x64|amd64|arm64|aarch64|i[36]86|linux\w*|win\w*|setup|installer|noarch|all)$`)
)

// appNameFrom guesses the app's name from a file name; "" if nothing useful.
func appNameFrom(file string) string {
	if f := foreignByName(file); f != nil {
		for _, suffix := range f.suffixes {
			if strings.HasSuffix(strings.ToLower(file), suffix) {
				file = file[:len(file)-len(suffix)]
				break
			}
		}
	}
	var words []string
	for _, w := range regexp.MustCompile(`[-_. ]+`).Split(file, -1) {
		if w == "" || w[0] >= '0' && w[0] <= '9' || archWord.MatchString(w) {
			break
		}
		words = append(words, w)
	}
	name := strings.Join(words, "-")
	if strings.EqualFold(name, "app") || strings.EqualFold(name, "download") || strings.EqualFold(name, "latest") {
		return ""
	}
	return name
}

func describeForeign(f *foreignFormat, file string, remote bool) *unsupportedFile {
	u := &unsupportedFile{Type: f.kind, File: file, What: f.what, Advice: []string{}}
	for _, c := range f.install {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		arg := "./" + file
		if !safeFileName.MatchString(file) {
			arg = "./<the file>"
		}
		how := "Your system can install it: " + fmt.Sprintf(c[1], arg)
		if f.kind == "java" {
			how = "You can run it yourself: " + fmt.Sprintf(c[1], arg)
		} else if remote {
			how = "Your system can install it: download it, then run " + fmt.Sprintf(c[1], arg)
		}
		u.Advice = append(u.Advice, how)
		break
	}
	if f.advice != "" {
		u.Advice = append(u.Advice, f.advice)
	}
	if f.kind != "web" {
		u.Search = appNameFrom(file)
	}
	if f.store {
		if s := systemStore(); s != nil {
			u.Store = s.Name
		}
	}
	return u
}

// refuse ends the command with an explanation.
func refuse(f *foreignFormat, file string, remote bool) {
	u := describeForeign(f, file, remote)
	subject := file
	if f.kind == "web" {
		subject = "This link"
	}
	lines := append([]string{fmt.Sprintf("%s is %s. Brunton installs %s.", subject, u.What, supportedFormats)}, u.Advice...)
	var look []string
	if u.Store != "" {
		look = append(look, "in "+u.Store)
	}
	if u.Search != "" {
		look = append(look, "with: brunton search "+u.Search)
	}
	if len(look) > 0 {
		lines = append(lines, "Or look for the app "+strings.Join(look, ", or "))
	}
	panic(fatal{msg: strings.Join(lines, "\n  "), foreign: u})
}

// --- the system's app store ---

type appStore struct {
	Name string
	path string // its desktop entry
}

var storeEntries = []string{ // most specific first: several can be installed
	"mintinstall", "com.system76.CosmicStore", "io.elementary.appcenter", "mx-packageinstaller", "org.manjaro.pamac.manager",
	"snap-store_snap-store", "snap-store_ubuntu-software", "org.kde.discover", "org.gnome.Software", "octopi",
}

func storeIn(dataDirs []string) *appStore {
	for _, id := range storeEntries {
		for _, dir := range dataDirs {
			p := filepath.Join(dir, "applications", id+".desktop")
			if d := parseDesktop(p); d != nil {
				return &appStore{Name: d.get("Desktop Entry", "Name", id), path: p}
			}
		}
	}
	return nil
}

func systemStore() *appStore {
	// a background service may not see the snap and flatpak folders in XDG_DATA_DIRS
	return storeIn(append(xdgDataDirs(), "/usr/local/share", "/usr/share", "/var/lib/snapd/desktop", "/var/lib/flatpak/exports/share"))
}

// openStore starts the app store. Nothing from outside reaches the command.
func openStore() (string, error) {
	s := systemStore()
	if s == nil {
		return "", fmt.Errorf("no app store found on this system")
	}
	if _, err := exec.LookPath("gio"); err != nil {
		return "", fmt.Errorf("cannot open %s from here; start it from your app menu", s.Name)
	}
	if err := exec.Command("gio", "launch", s.path).Start(); err != nil {
		return "", err
	}
	return s.Name, nil
}
