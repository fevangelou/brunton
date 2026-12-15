// brunton — install AppImages and portable app bundles (tar.gz / zip /
// tar.xz) as proper Linux desktop applications.
//
// Integrates an AppImage into the desktop: application menu entry, icons,
// MIME/URL-scheme handlers and a terminal launcher. User-level install (no
// root needed). Re-running with a newer build of the same app upgrades it in
// place. Detects how each app can be updated (built-in updater, zsync, or
// manual re-fetch).
//
// Zero runtime dependencies: single static binary, Go standard library only.
package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const version = "1.0"
const releaseDate = "2026-12-14"
const projectURL = "https://brunton.nuevvo.com"

// figlet-standard "Brunton" (regenerate: figlet -f standard Brunton)
const logo = ` ____                   _
| __ ) _ __ _   _ _ __ | |_ ___  _ __
|  _ \| '__| | | | '_ \| __/ _ \| '_ \
| |_) | |  | |_| | | | | || (_) | | | |
|____/|_|   \__,_|_| |_|\__\___/|_| |_|`

const (
	appDirName     = "brunton" // under XDG data home (was "appimages" in pre-release dev)
	legacyAppDir   = "appimages"
	metaFile       = "brunton.json"
	legacyMetaFile = "apprunner.json" // pre-rename installs; migrated on read
)

// migrateLegacyRoot moves pre-release legacy installs from appimages/ to brunton/.
func migrateLegacyRoot() {
	old := filepath.Join(xdgDataHome(), legacyAppDir)
	new := appsRoot()
	if dirExists(old) && !dirExists(new) {
		if os.Rename(old, new) == nil {
			info("Migrated app directory: %s → %s", old, new)
		}
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// fatal carries a user-facing error; main recovers it and exits 1.
// Using panic instead of os.Exit lets batch operations (update --all)
// catch per-app failures and continue.
type fatal struct {
	msg     string
	foreign *unsupportedFile // set when the file is of a type Brunton cannot install
}

func die(format string, a ...any) {
	panic(fatal{msg: fmt.Sprintf(format, a...)})
}

func info(format string, a ...any) {
	if jsonMode {
		return
	}
	fmt.Printf(format+"\n", a...)
}

// --- JSON output mode (--json): machine-readable results for GUIs/scripts ---

var (
	jsonMode       bool
	jsonResult     any
	installOutcome struct {
		action string
		meta   *metadata
	}
)

func emitJSON(v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot encode JSON: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}

func setInstallOutcome(action string, m *metadata) {
	installOutcome.action = action
	installOutcome.meta = m
}

// --- terminal colors (TTY-aware, honors NO_COLOR) ---

var useColor = func() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	st, err := os.Stdout.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}()

// paint wraps s in an ANSI code when colors are enabled. Only use it on
// whole lines or trailing cells — escape bytes would break column padding.
func paint(code, s string) string {
	if !useColor || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func paintMethod(method string) string {
	switch method {
	case "self":
		return paint("32", method) // green
	case "zsync":
		return paint("36", method) // cyan
	default:
		return paint("33", method) // yellow (manual)
	}
}

func updateLegend(long bool) string {
	manual := "brunton add <newer file>"
	if !long {
		manual = "re-fetch"
	}
	return paint("1", "UPDATE: ") +
		paint("32", "self") + " = app updates itself · " +
		paint("36", "zsync") + " = AppImageUpdate · " +
		paint("33", "manual") + " = " + manual
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		die("cannot determine home directory: %v", err)
	}
	return h
}

func xdgDataHome() string {
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return v
	}
	return filepath.Join(homeDir(), ".local", "share")
}

func xdgDataDirs() []string {
	if v := os.Getenv("XDG_DATA_DIRS"); v != "" {
		return strings.Split(v, ":")
	}
	return []string{"/usr/local/share", "/usr/share"}
}

func appsRoot() string        { return filepath.Join(xdgDataHome(), appDirName) }
func applicationsDir() string { return filepath.Join(xdgDataHome(), "applications") }
func iconsDir() string        { return filepath.Join(xdgDataHome(), "icons", "hicolor") }
func binDir() string          { return filepath.Join(homeDir(), ".local", "bin") }

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = nonSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "appimage"
	}
	return s
}

func sha256Of(path string) string {
	f, err := os.Open(path)
	if err != nil {
		die("%v", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		die("cannot read %s: %v", path, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// appimageType returns 2 (ELF+squashfs), 1 (ISO9660) or 0.
func appimageType(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	head := make([]byte, 16)
	if _, err := io.ReadFull(f, head); err != nil {
		return 0
	}
	if bytes.Equal(head[:4], []byte{0x7f, 'E', 'L', 'F'}) && bytes.Equal(head[8:11], []byte{'A', 'I', 2}) {
		return 2
	}
	// Some builders leave out the marker (Beeper's AppImage): a 64-bit ELF
	// runtime followed directly by a squashfs or DwarFS image is one too.
	if bytes.Equal(head[:5], []byte{0x7f, 'E', 'L', 'F', 2}) && head[5] == 1 {
		elfHead := make([]byte, 64)
		if _, err := f.ReadAt(elfHead, 0); err == nil {
			end := int64(binary.LittleEndian.Uint64(elfHead[0x28:])) +
				int64(binary.LittleEndian.Uint16(elfHead[0x3a:]))*int64(binary.LittleEndian.Uint16(elfHead[0x3c:]))
			magic := make([]byte, 6)
			if end > 0 {
				if _, err := f.ReadAt(magic, end); err == nil && (string(magic[:4]) == "hsqs" || string(magic) == "DWARFS") {
					return 2
				}
			}
		}
	}
	if _, err := f.Seek(0x8001, io.SeekStart); err == nil {
		magic := make([]byte, 5)
		if _, err := io.ReadFull(f, magic); err == nil && string(magic) == "CD001" {
			return 1
		}
	}
	return 0
}

// embeddedUpdateInfo returns the AppImage's .upd_info string (e.g. "zsync|https://…").
func embeddedUpdateInfo(path string) string {
	f, err := elf.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sec := f.Section(".upd_info")
	if sec == nil {
		return ""
	}
	data, err := sec.Data()
	if err != nil {
		return ""
	}
	if i := bytes.IndexByte(data, 0); i >= 0 {
		data = data[:i]
	}
	return strings.TrimSpace(string(data))
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

// ---------------------------------------------------------------------------
// .desktop parsing (order- and case-preserving INI)
// ---------------------------------------------------------------------------

type section struct {
	name   string
	keys   []string
	values map[string]string
}

type desktopFile struct {
	sections []*section
}

func (d *desktopFile) section(name string) *section {
	for _, s := range d.sections {
		if s.name == name {
			return s
		}
	}
	return nil
}

func (d *desktopFile) addSection(name string) *section {
	if s := d.section(name); s != nil {
		return s
	}
	s := &section{name: name, values: map[string]string{}}
	d.sections = append(d.sections, s)
	return s
}

func (s *section) get(key, fallback string) string {
	if v, ok := s.values[key]; ok {
		return v
	}
	return fallback
}

func (s *section) set(key, value string) {
	if _, ok := s.values[key]; !ok {
		s.keys = append(s.keys, key)
	}
	s.values[key] = value
}

func (d *desktopFile) get(sec, key, fallback string) string {
	if s := d.section(sec); s != nil {
		return s.get(key, fallback)
	}
	return fallback
}

func parseDesktop(path string) *desktopFile {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	d := &desktopFile{}
	var cur *section
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = d.addSection(line[1 : len(line)-1])
			continue
		}
		if cur == nil {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			key := strings.TrimSpace(line[:i])
			value := strings.TrimSpace(line[i+1:])
			cur.set(key, value)
		}
	}
	if d.section("Desktop Entry") == nil {
		return nil
	}
	return d
}

func findDesktopFile(root, appimageStem string) string {
	var candidates []string
	for _, pattern := range []string{
		filepath.Join(root, "*.desktop"),
		filepath.Join(root, "usr", "share", "applications", "*.desktop"),
	} {
		matches, _ := filepath.Glob(pattern)
		sort.Strings(matches)
		candidates = append(candidates, matches...)
	}
	if len(candidates) == 0 {
		return ""
	}
	for _, c := range candidates {
		stem := strings.TrimSuffix(filepath.Base(c), ".desktop")
		if strings.EqualFold(stem, appimageStem) {
			return c
		}
	}
	for _, c := range candidates {
		if d := parseDesktop(c); d != nil &&
			d.get("Desktop Entry", "Type", "") == "Application" &&
			d.get("Desktop Entry", "NoDisplay", "false") != "true" {
			return c
		}
	}
	return candidates[0]
}

// ---------------------------------------------------------------------------
// extraction
// ---------------------------------------------------------------------------

func extractAppImage(path, workdir string) string {
	exe := path
	if st, err := os.Stat(path); err != nil || st.Mode()&0o111 == 0 {
		exe = filepath.Join(workdir, "source.AppImage")
		if err := copyFile(path, exe, 0o755); err != nil {
			die("cannot copy AppImage for extraction: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--appimage-extract")
	cmd.Dir = workdir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	root := filepath.Join(workdir, "squashfs-root")
	if err != nil || !dirExists(root) {
		output := stderr.String()
		if output == "" {
			output = stdout.String()
		}
		lines := strings.Split(strings.TrimSpace(output), "\n")
		if len(lines) > 5 {
			lines = lines[len(lines)-5:]
		}
		detail := strings.Join(lines, "\n  ")
		if err != nil {
			detail = err.Error() + "\n  " + detail
		}
		die("could not extract AppImage:\n  %s", detail)
	}
	return root
}

// ---------------------------------------------------------------------------
// icons
// ---------------------------------------------------------------------------

type iconCandidate struct {
	sizeDir string // "" = detect from file
	path    string
}

func pngSize(path string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	data := make([]byte, 26)
	if _, err := io.ReadFull(f, data); err != nil {
		return 0, 0, false
	}
	if !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) ||
		string(data[12:16]) != "IHDR" {
		return 0, 0, false
	}
	return int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24])), true
}

// hicolorSizes are the sizes every hicolor index.theme lists. Desktops ignore
// any other folder, so an icon in e.g. 1024x1024/ is never shown.
var hicolorSizes = []int{16, 22, 24, 32, 36, 48, 64, 72, 96, 128, 192, 256, 512}

func isHicolorDir(dir string) bool {
	for _, n := range hicolorSizes {
		if dir == fmt.Sprintf("%dx%d", n, n) {
			return true
		}
	}
	return dir == "scalable"
}

// iconSizeDir picks the hicolor folder for an icon file: the largest listed
// size it fills. Toolkits scale the file themselves.
func iconSizeDir(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		return "scalable"
	}
	w, h, ok := pngSize(path)
	if !ok || w != h {
		return "256x256"
	}
	best := hicolorSizes[0]
	for _, n := range hicolorSizes {
		if n <= w {
			best = n
		}
	}
	return fmt.Sprintf("%dx%d", best, best)
}

func isIconExt(ext string) bool {
	return ext == ".png" || ext == ".svg" || ext == ".xpm"
}

func collectIcons(root, iconName string) []iconCandidate {
	var found []iconCandidate
	add := func(sizeDir, path string) {
		if isIconExt(strings.ToLower(filepath.Ext(path))) {
			found = append(found, iconCandidate{sizeDir, path})
		}
	}
	if iconName != "" {
		matches, _ := filepath.Glob(filepath.Join(root, "usr", "share", "icons", "hicolor", "*", "apps", iconName+".*"))
		sort.Strings(matches)
		for _, p := range matches {
			add(filepath.Base(filepath.Dir(filepath.Dir(p))), p)
		}
		matches, _ = filepath.Glob(filepath.Join(root, "usr", "share", "pixmaps", iconName+".*"))
		sort.Strings(matches)
		for _, p := range matches {
			add("256x256", p)
		}
		matches, _ = filepath.Glob(filepath.Join(root, iconName+".*"))
		sort.Strings(matches)
		for _, p := range matches {
			if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
				continue // top-level icons are usually symlinks into hicolor
			}
			add("", p)
		}
	}
	if len(found) == 0 {
		dirIcon := filepath.Join(root, ".DirIcon")
		if resolved, err := filepath.EvalSymlinks(dirIcon); err == nil {
			found = append(found, iconCandidate{"", resolved})
		}
	}
	return found
}

// ensureIconTheme makes the user hicolor dir a valid, cacheable icon theme.
// Without index.theme, a pre-existing stale icon-theme.cache can hide newly
// installed icons from GTK/GNOME entirely.
func ensureIconTheme() {
	dir := iconsDir()
	if !dirExists(dir) {
		return
	}
	index := filepath.Join(dir, "index.theme")
	if fileExists(index) {
		return
	}
	// prefer the system hicolor index.theme (complete directory list)
	for _, base := range xdgDataDirs() {
		src := filepath.Join(base, "icons", "hicolor", "index.theme")
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(index, data, 0o644)
			return
		}
	}
	// otherwise generate a minimal one covering the directories present
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var dirs []string
	var buf bytes.Buffer
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		size := e.Name()
		sub, err := os.ReadDir(filepath.Join(dir, size))
		if err != nil {
			continue
		}
		for _, s := range sub {
			if !s.IsDir() {
				continue
			}
			d := size + "/" + s.Name()
			dirs = append(dirs, d)
			fmt.Fprintf(&buf, "\n[%s]\n", d)
			if size == "scalable" {
				buf.WriteString("Size=128\nMinSize=1\nMaxSize=512\nContext=Applications\nType=Scalable\n")
			} else if n, err := strconv.Atoi(strings.SplitN(size, "x", 2)[0]); err == nil {
				fmt.Fprintf(&buf, "Size=%d\nContext=Applications\nType=Threshold\n", n)
			}
		}
	}
	if len(dirs) == 0 {
		return
	}
	var out bytes.Buffer
	out.WriteString("[Icon Theme]\nName=Hicolor\nComment=Fallback icon theme\nDirectories=")
	out.WriteString(strings.Join(dirs, ","))
	out.Write(buf.Bytes())
	_ = os.WriteFile(index, out.Bytes(), 0o644)
}

// installIcons installs icons as <appID>.<ext> into the user's hicolor theme.
// Returns the icon name for the desktop entry ("" if none) and installed paths
// relative to iconsDir().
func installIcons(root, iconName, appID string) (string, []string) {
	var installed []string
	sizesUsed := map[string]bool{}
	icons := collectIcons(root, iconName)
	// exact sizes first: a remapped icon only fills a size nobody ships
	sort.SliceStable(icons, func(i, j int) bool {
		return isHicolorDir(icons[i].sizeDir) && !isHicolorDir(icons[j].sizeDir)
	})
	for _, c := range icons {
		ext := strings.ToLower(filepath.Ext(c.path))
		sizeDir := c.sizeDir
		if !isHicolorDir(sizeDir) {
			sizeDir = iconSizeDir(c.path)
		}
		if sizesUsed[sizeDir] && ext != ".svg" {
			continue // one icon per size; keep the first
		}
		destDir := filepath.Join(iconsDir(), sizeDir, "apps")
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			die("cannot create icon dir: %v", err)
		}
		dest := filepath.Join(destDir, appID+ext)
		if err := copyFile(c.path, dest, 0o644); err != nil {
			die("cannot install icon: %v", err)
		}
		rel, _ := filepath.Rel(iconsDir(), dest)
		installed = append(installed, rel)
		sizesUsed[sizeDir] = true
	}
	if len(installed) == 0 {
		return "", nil
	}
	ensureIconTheme()
	return appID, installed
}

// ---------------------------------------------------------------------------
// desktop entry rewriting
// ---------------------------------------------------------------------------

var fieldCode = regexp.MustCompile(`^%[fFuUdDnNickvm]$`)

func quoteExecArg(arg string) string {
	if strings.ContainsAny(arg, " \t\"\\$`") {
		escaped := regexp.MustCompile(`(["\\$`+"`"+`])`).ReplaceAllString(arg, `\$1`)
		return `"` + escaped + `"`
	}
	return arg
}

// splitExec splits a desktop Exec value honouring double quotes and backslash
// escapes (freedesktop desktop-entry spec).
func splitExec(value string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote, hasToken := false, false
	flush := func() {
		if hasToken {
			tokens = append(tokens, cur.String())
			cur.Reset()
			hasToken = false
		}
	}
	runes := []rune(value)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\\' && i+1 < len(runes):
			i++
			cur.WriteRune(runes[i])
			hasToken = true
		case r == '"':
			inQuote = !inQuote
			hasToken = true
		case (r == ' ' || r == '\t') && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
			hasToken = true
		}
	}
	flush()
	return tokens
}

func rewriteExec(value, target string) string {
	tokens := splitExec(value)
	if len(tokens) == 0 {
		return quoteExecArg(target)
	}
	tokens[0] = target
	parts := make([]string, len(tokens))
	for i, t := range tokens {
		if fieldCode.MatchString(t) {
			parts[i] = t
		} else {
			parts[i] = quoteExecArg(t)
		}
	}
	return strings.Join(parts, " ")
}

func writeDesktopEntry(src *desktopFile, dest, target, appID, iconName, ver string) {
	d := &desktopFile{}
	for _, s := range src.sections {
		ns := d.addSection(s.name)
		for _, k := range s.keys {
			ns.set(k, s.values[k])
		}
	}
	de := d.addSection("Desktop Entry")
	de.set("Exec", rewriteExec(de.get("Exec", "AppRun"), target))
	de.set("TryExec", target)
	if iconName != "" {
		de.set("Icon", iconName)
	}
	if ver != "" {
		de.set("X-AppImage-Version", ver)
	}
	if de.get("Categories", "") == "" {
		de.set("Categories", "Utility;")
	}
	de.set("X-Brunton-Managed", "true")
	for _, s := range d.sections {
		if strings.HasPrefix(s.name, "Desktop Action") {
			if _, ok := s.values["Exec"]; ok {
				s.set("Exec", rewriteExec(s.values["Exec"], target))
			}
		}
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		die("cannot create applications dir: %v", err)
	}
	var buf bytes.Buffer
	buf.WriteString("# Installed by brunton — do not edit; re-run brunton to upgrade.\n")
	for _, s := range d.sections {
		fmt.Fprintf(&buf, "[%s]\n", s.name)
		for _, k := range s.keys {
			fmt.Fprintf(&buf, "%s=%s\n", k, s.values[k])
		}
		buf.WriteString("\n")
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		die("cannot write desktop entry: %v", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		die("cannot install desktop entry: %v", err)
	}
}

func validateDesktop(path string) {
	if _, err := exec.LookPath("desktop-file-validate"); err != nil {
		return
	}
	out, err := exec.Command("desktop-file-validate", path).CombinedOutput()
	if err != nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			info("  warning: %s", line)
		}
	}
}

func refreshDatabases() {
	if _, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command("update-desktop-database", applicationsDir()).Run()
	}
	if _, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
		if fileExists(filepath.Join(iconsDir(), "index.theme")) {
			_ = exec.Command("gtk-update-icon-cache", "-f", "-t", iconsDir()).Run()
		}
	}
}

// ---------------------------------------------------------------------------
// update-capability detection
// ---------------------------------------------------------------------------

type updateInfo struct {
	Method    string `json:"method"`              // self | zsync | manual
	Mechanism string `json:"mechanism,omitempty"` // electron-updater, AppImageUpdate, …
	Provider  string `json:"provider,omitempty"`  // github, generic, …
	Owner     string `json:"owner,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Channel   string `json:"channel,omitempty"`
	FeedURL   string `json:"feed_url,omitempty"`
}

func (u updateInfo) summary() string {
	switch u.Method {
	case "self":
		s := "self (" + u.Mechanism
		if u.Owner != "" && u.Repo != "" {
			s += " → " + u.Provider + ":" + u.Owner + "/" + u.Repo
		}
		return s + ")"
	case "zsync":
		return "zsync (AppImageUpdate)"
	case "manual":
		if u.Provider == "vscode" {
			return "manual (brunton update uses the app's update service)"
		}
		return "manual (re-fetch newer build)"
	default:
		return "manual (re-fetch newer build)"
	}
}

// --- asar archive reading (Electron) ---

type asarNode struct {
	Files    map[string]*asarNode `json:"files"`
	Size     int64                `json:"size"`
	Offset   string               `json:"offset"`
	Unpacked bool                 `json:"unpacked"`
}

type asarArchive struct {
	f         *os.File
	dataStart int64
	root      *asarNode
}

func openAsar(path string) (*asarArchive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 16)
	if _, err := io.ReadFull(f, head); err != nil {
		f.Close()
		return nil, err
	}
	if binary.LittleEndian.Uint32(head[0:4]) != 4 {
		f.Close()
		return nil, fmt.Errorf("not an asar archive")
	}
	headerPickleSize := int64(binary.LittleEndian.Uint32(head[4:8]))
	jsonLen := int64(binary.LittleEndian.Uint32(head[12:16]))
	if jsonLen <= 0 || jsonLen > 64<<20 || headerPickleSize < jsonLen {
		f.Close()
		return nil, fmt.Errorf("invalid asar header")
	}
	buf := make([]byte, jsonLen)
	if _, err := io.ReadFull(f, buf); err != nil {
		f.Close()
		return nil, err
	}
	var root asarNode
	if err := json.Unmarshal(buf, &root); err != nil {
		f.Close()
		return nil, err
	}
	return &asarArchive{f: f, dataStart: 8 + headerPickleSize, root: &root}, nil
}

func (a *asarArchive) close() { a.f.Close() }

// walk yields every node with its path, depth-first, keys sorted.
func (a *asarArchive) walk(fn func(path string, n *asarNode)) {
	var rec func(prefix string, n *asarNode)
	rec = func(prefix string, n *asarNode) {
		keys := make([]string, 0, len(n.Files))
		for k := range n.Files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := n.Files[k]
			p := prefix + "/" + k
			fn(p, child)
			if child.Files != nil {
				rec(p, child)
			}
		}
	}
	rec("", a.root)
}

func (a *asarArchive) find(name string) (string, *asarNode) {
	if n, ok := a.root.Files[name]; ok {
		return "/" + name, n
	}
	var foundPath string
	var foundNode *asarNode
	a.walk(func(p string, n *asarNode) {
		if foundNode == nil && filepath.Base(p) == name {
			foundPath, foundNode = p, n
		}
	})
	return foundPath, foundNode
}

func (a *asarArchive) read(n *asarNode) ([]byte, error) {
	if n.Offset == "" || n.Size <= 0 || n.Size > 64<<20 {
		return nil, fmt.Errorf("unreadable asar entry")
	}
	off, err := strconv.ParseInt(n.Offset, 10, 64)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, n.Size)
	if _, err := a.f.ReadAt(buf, a.dataStart+off); err != nil {
		return nil, err
	}
	return buf, nil
}

// --- electron updater detection ---

var (
	githubRepoRe = regexp.MustCompile(`github\.com[/:]([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?(?:[/\s"]|$)`)
	githubFeedRe = regexp.MustCompile(`https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/releases[A-Za-z0-9_./-]*`)
)

// publicHTTPS reports whether raw is an https address on a public host.
func publicHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return false
	}
	return true
}

func parseAppUpdateYML(data []byte) updateInfo {
	ui := updateInfo{Method: "self", Mechanism: "electron-updater"}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.Trim(strings.TrimSpace(line[i+1:]), `"'`)
		switch key {
		case "provider":
			ui.Provider = val
		case "owner":
			ui.Owner = val
		case "repo":
			ui.Repo = val
		case "channel":
			ui.Channel = val
		case "url":
			ui.FeedURL = val
		}
	}
	// a feed the app cannot reach (a developer's machine, plain http) is no updater
	if ui.FeedURL != "" && !publicHTTPS(ui.FeedURL) {
		return updateInfo{Method: "manual"}
	}
	if ui.Provider == "github" && ui.Owner != "" && ui.Repo != "" && ui.FeedURL == "" &&
		(ui.Channel == "" || ui.Channel == "latest") {
		ui.FeedURL = fmt.Sprintf("https://github.com/%s/%s/releases/latest/download", ui.Owner, ui.Repo)
	}
	return ui
}

func packageJSONRepo(data []byte) (owner, repo string) {
	var pkg struct {
		Repository json.RawMessage `json:"repository"`
	}
	if json.Unmarshal(data, &pkg) != nil || len(pkg.Repository) == 0 {
		return "", ""
	}
	var obj struct {
		URL string `json:"url"`
	}
	raw := string(pkg.Repository)
	if json.Unmarshal(pkg.Repository, &obj) == nil && obj.URL != "" {
		raw = obj.URL
	} else {
		raw = strings.Trim(raw, `"`)
	}
	if m := githubRepoRe.FindStringSubmatch(raw); m != nil {
		return m[1], m[2]
	}
	return "", ""
}

func hasUpdaterMarkers(data []byte) bool {
	return bytes.Contains(data, []byte("electron-updater")) ||
		(bytes.Contains(data, []byte("autoUpdater")) && bytes.Contains(data, []byte("setFeedURL")))
}

// pickFeed prefers a GitHub releases URL matching the package repository,
// and among those, the stable "latest/download" feed over prerelease channels.
func pickFeed(data []byte, owner, repo string) string {
	matches := githubFeedRe.FindAll(data, -1)
	var repoLatest, repoMatch, anyLatest, fallback string
	for _, m := range matches {
		s := string(m)
		isRepo := owner != "" && strings.Contains(s, "github.com/"+owner+"/"+repo+"/")
		isLatest := strings.Contains(s, "/latest/download")
		switch {
		case isRepo && isLatest && repoLatest == "":
			repoLatest = s
		case isRepo && repoMatch == "":
			repoMatch = s
		case isLatest && anyLatest == "":
			anyLatest = s
		case fallback == "" && strings.Contains(s, "/download/"):
			fallback = s
		}
	}
	for _, s := range []string{repoLatest, repoMatch, anyLatest, fallback} {
		if s != "" {
			return s
		}
	}
	return ""
}

// jsRank orders JS candidates: main entry first, then likely main-process files.
func jsRank(p, mainEntry string) int {
	if mainEntry != "" && strings.TrimPrefix(p, "/") == mainEntry {
		return 0
	}
	if strings.Contains(p, "main") || filepath.Base(p) == "index.js" {
		return 1
	}
	return 2
}

func detectElectronAsar(path string) *updateInfo {
	a, err := openAsar(path)
	if err != nil {
		return nil
	}
	defer a.close()

	// 1. standard electron-builder config
	if _, n := a.find("app-update.yml"); n != nil {
		if data, err := a.read(n); err == nil {
			ui := parseAppUpdateYML(data)
			return &ui
		}
	}

	// 2. bundled apps: package.json repo + JS bundle markers
	var owner, repo, mainEntry string
	if _, n := a.find("package.json"); n != nil {
		if data, err := a.read(n); err == nil {
			owner, repo = packageJSONRepo(data)
			var pkg struct {
				Main string `json:"main"`
			}
			if json.Unmarshal(data, &pkg) == nil {
				mainEntry = strings.TrimPrefix(pkg.Main, "./")
			}
		}
	}
	_, updaterNode := a.find("electron-updater")
	hasUpdaterModule := updaterNode != nil

	type jsRef struct {
		path string
		node *asarNode
	}
	var refs []jsRef
	a.walk(func(p string, n *asarNode) {
		ext := strings.ToLower(filepath.Ext(p))
		if n.Files != nil || n.Offset == "" || n.Unpacked {
			return
		}
		if ext != ".js" && ext != ".cjs" && ext != ".mjs" {
			return
		}
		if n.Size <= 0 || n.Size > 30<<20 {
			return
		}
		refs = append(refs, jsRef{p, n})
	})
	sort.SliceStable(refs, func(i, j int) bool {
		return jsRank(refs[i].path, mainEntry) < jsRank(refs[j].path, mainEntry)
	})
	found, feed := false, ""
	var scanned int64
	for _, r := range refs {
		if scanned > 200<<20 {
			break
		}
		data, err := a.read(r.node)
		if err != nil {
			continue
		}
		scanned += int64(len(data))
		if hasUpdaterMarkers(data) {
			found, feed = true, pickFeed(data, owner, repo)
			break
		}
	}
	if found || hasUpdaterModule {
		ui := updateInfo{Method: "self", Mechanism: "electron-updater", Provider: "github", Owner: owner, Repo: repo, FeedURL: feed}
		if feed == "" && owner != "" && repo != "" {
			ui.FeedURL = fmt.Sprintf("https://github.com/%s/%s/releases/latest/download", owner, repo)
		}
		if feed != "" && !strings.Contains(feed, "github.com") {
			ui.Provider = "generic"
		}
		return &ui
	}
	return nil
}

func detectElectronDir(dir string) *updateInfo {
	if data, err := os.ReadFile(filepath.Join(dir, "app-update.yml")); err == nil {
		ui := parseAppUpdateYML(data)
		return &ui
	}
	var owner, repo, mainEntry string
	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		owner, repo = packageJSONRepo(data)
		var pkg struct {
			Main string `json:"main"`
		}
		if json.Unmarshal(data, &pkg) == nil {
			mainEntry = strings.TrimPrefix(pkg.Main, "./")
		}
	}
	hasUpdaterModule := dirExists(filepath.Join(dir, "node_modules", "electron-updater"))
	var paths []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".js" && ext != ".cjs" && ext != ".mjs" {
			return nil
		}
		if st, err := d.Info(); err != nil || st.Size() <= 0 || st.Size() > 30<<20 {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	sort.SliceStable(paths, func(i, j int) bool {
		return jsRank(paths[i], mainEntry) < jsRank(paths[j], mainEntry)
	})
	found, feed := false, ""
	var scanned int64
	for _, p := range paths {
		if scanned > 200<<20 {
			break
		}
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		scanned += int64(len(data))
		if hasUpdaterMarkers(data) {
			found, feed = true, pickFeed(data, owner, repo)
			break
		}
	}
	if found || hasUpdaterModule {
		ui := updateInfo{Method: "self", Mechanism: "electron-updater", Provider: "github", Owner: owner, Repo: repo, FeedURL: feed}
		if feed == "" && owner != "" && repo != "" {
			ui.FeedURL = fmt.Sprintf("https://github.com/%s/%s/releases/latest/download", owner, repo)
		}
		if feed != "" && !strings.Contains(feed, "github.com") {
			ui.Provider = "generic"
		}
		return &ui
	}
	return nil
}

// vscodeUpdate reads the update service of a VS Code-based app (Devin,
// Windsurf, VSCodium, …). Their bundled code mentions electron's autoUpdater
// and github.com/microsoft/vscode, so the Electron checks would mistake them
// for self-updating apps; on Linux, archives of them never update themselves.
func vscodeUpdate(root string) *updateInfo {
	data, err := os.ReadFile(filepath.Join(root, "resources", "app", "product.json"))
	if err != nil {
		return nil
	}
	var p struct {
		Quality   string `json:"quality"`
		UpdateURL string `json:"updateUrl"`
	}
	if json.Unmarshal(data, &p) != nil {
		return nil
	}
	u := &updateInfo{Method: "manual"}
	host := ""
	if pu, err := url.Parse(p.UpdateURL); err == nil {
		host = strings.ToLower(pu.Hostname())
	}
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	// GitHub release pages are followed through the source URL instead
	if strings.HasPrefix(p.UpdateURL, "https://") && host != "" && !strings.HasSuffix(host, "example.com") && host != "github.com" &&
		regexp.MustCompile(`^[a-z]+$`).MatchString(p.Quality) && arch != "" {
		u.Mechanism, u.Provider = "VS Code update service", "vscode"
		u.FeedURL = strings.TrimRight(p.UpdateURL, "/") + "/api/update/linux-" + arch + "/" + p.Quality + "/latest"
	}
	return u
}

func detectUpdate(root, appimage string) updateInfo {
	// electron-updater config can sit next to the asar (Antigravity/Google style)
	if data, err := os.ReadFile(filepath.Join(root, "resources", "app-update.yml")); err == nil {
		return parseAppUpdateYML(data)
	}
	if vs := vscodeUpdate(root); vs != nil {
		return *vs
	}
	if eu := detectElectronAsar(filepath.Join(root, "resources", "app.asar")); eu != nil {
		return *eu
	}
	if eu := detectElectronDir(filepath.Join(root, "resources", "app")); eu != nil {
		return *eu
	}
	if z := embeddedUpdateInfo(appimage); z != "" {
		feed := z
		if i := strings.Index(z, "|"); i >= 0 {
			feed = z[i+1:]
		}
		return updateInfo{Method: "zsync", Mechanism: "AppImageUpdate", FeedURL: feed}
	}
	return updateInfo{Method: "manual"}
}

// ---------------------------------------------------------------------------
// remote download
// ---------------------------------------------------------------------------

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// fileKind classifies a downloaded/local file: "appimage", "targz", "tarxz",
// "zip" or "".
func fileKind(path string) string {
	if appimageType(path) != 0 {
		return "appimage"
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	magic := make([]byte, 6)
	if _, err := io.ReadFull(f, magic); err != nil {
		return ""
	}
	switch {
	case magic[0] == 0x1f && magic[1] == 0x8b:
		return "targz"
	case bytes.Equal(magic, []byte{0xfd, '7', 'z', 'X', 'Z', 0x00}):
		return "tarxz"
	case bytes.Equal(magic[:4], []byte{'P', 'K', 0x03, 0x04}):
		return "zip"
	}
	return ""
}

func hasAppExt(name string) bool {
	name = strings.ToLower(name)
	for _, ext := range []string{".appimage", ".tar.gz", ".tgz", ".tar.xz", ".zip"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// downloadFile fetches a URL into destDir, returning the saved path.
func downloadFile(rawURL, destDir string) string { return downloadFileChecked(rawURL, destDir, "") }

// downloadFileChecked downloads, and when want (a SHA-256) is given, refuses a
// file that does not match it.
func downloadFileChecked(rawURL, destDir, want string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		die("invalid URL: %s", rawURL)
	}
	// a telling name saves the download; SourceForge links end in /download
	if p, err := url.PathUnescape(strings.TrimSuffix(u.Path, "/download")); err == nil {
		if f := foreignByName(p); f != nil {
			refuse(f, filepath.Base(p), true)
		}
	}
	if u.Scheme == "http" {
		info("  warning: downloading over plain HTTP (not encrypted)")
	}
	info("Downloading %s …", rawURL)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		die("%v", err)
	}
	req.Header.Set("User-Agent", "brunton/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		die("download failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		die("download failed: HTTP %s", resp.Status)
	}

	name := ""
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil && params["filename"] != "" {
			name = filepath.Base(params["filename"])
		}
	}
	if name == "" || name == "." || name == "/" {
		if p, err := url.PathUnescape(u.Path); err == nil {
			name = filepath.Base(p)
		}
		// "…/latest" style links redirect to the properly named file
		if final, err := url.PathUnescape(resp.Request.URL.Path); err == nil && !hasAppExt(name) && hasAppExt(final) {
			name = filepath.Base(final)
		}
	}
	if name == "" || name == "." || name == "/" {
		name = "download.AppImage"
	}
	if final, err := url.PathUnescape(resp.Request.URL.Path); err == nil && !hasAppExt(name) {
		if f := foreignByName(final); f != nil {
			refuse(f, filepath.Base(final), true)
		}
	}
	if f := foreignByName(name); f != nil {
		refuse(f, name, true)
	}
	// The first bytes, not the Content-Type, tell a web page from a file:
	// servers do label AppImages as text/html, and login pages as downloads.
	body := bufio.NewReaderSize(resp.Body, 256*1024)
	if head, _ := body.Peek(512); looksLikeHTML(head) {
		refuse(foreignOf("web"), name, true)
	}
	dest := filepath.Join(destDir, name)
	out, err := os.Create(dest)
	if err != nil {
		die("%v", err)
	}
	defer out.Close()

	tty := false
	if st, err := os.Stderr.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 && !jsonMode {
		tty = true
	}
	total := resp.ContentLength
	var done int64
	buf := make([]byte, 256*1024)
	lastPrint := time.Time{}
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				die("write failed: %v", werr)
			}
			done += int64(n)
			if tty && time.Since(lastPrint) > 200*time.Millisecond {
				lastPrint = time.Now()
				if total > 0 {
					fmt.Fprintf(os.Stderr, "\r  %s / %s (%d%%)   ", humanSize(done), humanSize(total), done*100/total)
				} else {
					fmt.Fprintf(os.Stderr, "\r  %s   ", humanSize(done))
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			die("download failed: %v", rerr)
		}
	}
	if tty {
		fmt.Fprintln(os.Stderr)
	}
	if want != "" {
		out.Close()
		if got := sha256Of(dest); !strings.EqualFold(got, want) {
			_ = os.Remove(dest)
			die("the download does not match the SHA-256 its publisher states (got %s, want %s); nothing was installed", got, strings.ToLower(want))
		}
		info("  saved %s (%s, SHA-256 verified)", name, humanSize(done))
		return dest
	}
	info("  saved %s (%s)", name, humanSize(done))
	return dest
}

// ---------------------------------------------------------------------------
// app catalogs (search / info / add by name)
// ---------------------------------------------------------------------------

const (
	officialFeedURL = "https://appimage.github.io/feed.json"
	// canonical AM database (ivan-hc/AM). Do NOT use pkgforge-community/AM-HF-SYNC:
	// it is a third-party cache mirror and can be badly stale (2.8k vs 10.5k apps).
	amBaseURL  = "https://raw.githubusercontent.com/ivan-hc/AM/main/programs/"
	catalogTTL = 24 * time.Hour
)

func cacheDir() string {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		base = filepath.Join(homeDir(), ".cache")
	}
	return filepath.Join(base, "brunton")
}

func archSuffix() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	case "386":
		return "i686"
	case "arm":
		return "armv7l"
	}
	return runtime.GOARCH
}

type catalogApp struct {
	Name         string
	Description  string
	Categories   []string
	Author       string
	License      string
	Catalog      string // "official" | "am" | "google"
	GitHub       string // owner/repo, if known
	DownloadPage string
	CLI          bool     // google catalog: CLI/SDK, no desktop integration
	Bins         []string // google catalog CLI: executables to symlink
}

// fetchCached downloads url into the cache (24h TTL); falls back to stale
// cache content when the network fails.
func fetchCached(url, name string, refresh bool) ([]byte, error) {
	path := filepath.Join(cacheDir(), name)
	if !refresh {
		if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < catalogTTL {
			if data, err := os.ReadFile(path); err == nil {
				return data, nil
			}
		}
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "brunton/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if data, rerr := os.ReadFile(path); rerr == nil {
			info("  warning: %v — using cached catalog", err)
			return data, nil
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if data, rerr := os.ReadFile(path); rerr == nil {
			info("  warning: catalog HTTP %s — using cached catalog", resp.Status)
			return data, nil
		}
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(cacheDir(), 0o755)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, path)
	}
	return data, nil
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)
var whitespaceRe = regexp.MustCompile(`\s+`)

func cleanDescription(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(s, " "))
}

func loadOfficialCatalog(refresh bool) []catalogApp {
	data, err := fetchCached(officialFeedURL, "feed.json", refresh)
	if err != nil {
		info("  warning: official catalog unavailable: %v", err)
		return nil
	}
	// the feed format is not finalized upstream — parse defensively:
	// categories may contain nulls; author names may be numbers
	var feed struct {
		Items []struct {
			Name        string    `json:"name"`
			Description string    `json:"description"`
			Categories  []*string `json:"categories"`
			Authors     []struct {
				Name any `json:"name"`
			} `json:"authors"`
			License *string `json:"license"`
			Links   []struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			} `json:"links"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &feed) != nil {
		info("  warning: official catalog feed is malformed")
		return nil
	}
	var out []catalogApp
	for _, it := range feed.Items {
		if it.Name == "" {
			continue
		}
		a := catalogApp{Name: it.Name, Description: cleanDescription(it.Description), Catalog: "official"}
		for _, c := range it.Categories {
			if c != nil {
				a.Categories = append(a.Categories, *c)
			}
		}
		if len(it.Authors) > 0 {
			switch v := it.Authors[0].Name.(type) {
			case string:
				a.Author = v
			case float64:
				a.Author = strconv.FormatInt(int64(v), 10)
			}
		}
		if it.License != nil {
			a.License = *it.License
		}
		for _, l := range it.Links {
			switch l.Type {
			case "GitHub":
				repo := strings.TrimPrefix(l.URL, "https://github.com/")
				repo = strings.Trim(repo, "/")
				if strings.Count(repo, "/") == 1 {
					a.GitHub = repo
				}
			case "Download":
				a.DownloadPage = l.URL
			}
		}
		out = append(out, a)
	}
	return out
}

func loadAMCatalog(refresh bool) []catalogApp {
	suffix := archSuffix()
	data, err := fetchCached(amBaseURL+suffix+"-appimages", "am-appimages-"+suffix, refresh)
	if err != nil {
		info("  warning: AM catalog unavailable: %v", err)
		return nil
	}
	var out []catalogApp
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "◆"))
		i := strings.Index(line, " : ")
		if i <= 0 {
			continue
		}
		out = append(out, catalogApp{
			Name:        strings.TrimSpace(line[:i]),
			Description: strings.TrimSpace(line[i+3:]),
			Catalog:     "am",
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// built-in catalogs: "google" (Google products shipped as portable Linux
// archives), "jetbrains" (its IDEs and Toolbox App) and "brunton" (curated
// apps resolved straight from their vendors). Every entry has a verified
// "latest" resolution mechanism.
// ---------------------------------------------------------------------------

func googlePageAsset(page, pattern string) (string, error) {
	html, err := fetchURLBytes(page)
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(pattern).Find(html)
	if m == nil {
		return "", fmt.Errorf("no matching download link on %s (page layout changed?)", page)
	}
	return string(m), nil
}

func googleArchX64() string {
	if runtime.GOARCH == "arm64" {
		return "arm"
	}
	return "x64"
}

func antigravityURL(base string) (string, error) {
	arch := googleArchX64()
	var pattern string
	switch base {
	case "Antigravity.tar.gz":
		pattern = `https://[A-Za-z0-9./_%-]+/linux-` + arch + `/Antigravity\.tar\.gz`
	case "Antigravity IDE.tar.gz":
		pattern = `https://[A-Za-z0-9./_%-]+/linux-` + arch + `/Antigravity%20IDE\.tar\.gz`
	default:
		return "", fmt.Errorf("unknown Antigravity product %q", base)
	}
	return googlePageAsset("https://antigravity.google/download", pattern)
}

func versionFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if uv := versionRe.FindString(u.Path); uv != "" {
		return regexp.MustCompile(`^\d+\.\d+(?:\.\d+){0,2}`).FindString(uv)
	}
	return ""
}

func resolveChromeForTesting() (string, string, error) {
	data, err := fetchURLBytes("https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json")
	if err != nil {
		return "", "", err
	}
	var d struct {
		Channels map[string]struct {
			Version   string `json:"version"`
			Downloads struct {
				Chrome []struct {
					Platform string `json:"platform"`
					URL      string `json:"url"`
				} `json:"chrome"`
			} `json:"downloads"`
		} `json:"channels"`
	}
	if json.Unmarshal(data, &d) != nil {
		return "", "", fmt.Errorf("malformed Chrome for Testing JSON")
	}
	platform := "linux64"
	if runtime.GOARCH == "arm64" {
		platform = "linux-arm64"
	}
	ch, ok := d.Channels["Stable"]
	if !ok {
		return "", "", fmt.Errorf("no Stable channel in Chrome for Testing JSON")
	}
	for _, dl := range ch.Downloads.Chrome {
		if dl.Platform == platform {
			return dl.URL, ch.Version, nil
		}
	}
	return "", "", fmt.Errorf("no %s build in Stable channel", platform)
}

func resolveChromiumSnapshot() (string, string, error) {
	data, err := fetchURLBytes("https://commondatastorage.googleapis.com/chromium-browser-snapshots/Linux_x64/LAST_CHANGE")
	if err != nil {
		return "", "", err
	}
	rev := strings.TrimSpace(string(data))
	if rev == "" || regexp.MustCompile(`^\d+$`).MatchString(rev) == false {
		return "", "", fmt.Errorf("unexpected LAST_CHANGE content")
	}
	return fmt.Sprintf("https://commondatastorage.googleapis.com/chromium-browser-snapshots/Linux_x64/%s/chrome-linux.zip", rev), "snapshot-" + rev, nil
}

func resolveFlutter() (string, string, error) {
	data, err := fetchURLBytes("https://storage.googleapis.com/flutter_infra_release/releases/releases_linux.json")
	if err != nil {
		return "", "", err
	}
	var d struct {
		CurrentRelease map[string]string `json:"current_release"`
		Releases       []struct {
			Hash        string `json:"hash"`
			Channel     string `json:"channel"`
			Version     string `json:"version"`
			DartSDKArch string `json:"dart_sdk_arch"`
			Archive     string `json:"archive"`
		} `json:"releases"`
	}
	if json.Unmarshal(data, &d) != nil {
		return "", "", fmt.Errorf("malformed Flutter releases JSON")
	}
	arch := "x64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	for _, r := range d.Releases {
		if r.Hash == d.CurrentRelease["stable"] && r.DartSDKArch == arch {
			return "https://storage.googleapis.com/flutter_infra_release/releases/" + r.Archive, r.Version, nil
		}
	}
	return "", "", fmt.Errorf("no stable Flutter release for %s", arch)
}

func resolveDart() (string, string, error) {
	data, err := fetchURLBytes("https://storage.googleapis.com/dart-archive/channels/stable/release/latest/VERSION")
	if err != nil {
		return "", "", err
	}
	var v struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &v) != nil {
		return "", "", fmt.Errorf("malformed Dart VERSION JSON")
	}
	arch := "x64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	return fmt.Sprintf("https://storage.googleapis.com/dart-archive/channels/stable/release/latest/zip/dartsdk-linux-%s-release.zip", arch), v.Version, nil
}

// builtinRelease is what a built-in entry resolves to.
type builtinRelease struct {
	url, version, sha256 string
}

type builtinEntry struct {
	hub     string
	name    string
	title   string // GUI apps: name shown in menus and lists
	desc    string
	cli     bool     // CLI/SDK: install files + bin symlinks, no desktop entry
	bins    []string // CLI: executables to link into ~/.local/bin
	archs   []string // supported runtime.GOARCH values; nil = all
	resolve func() (builtinRelease, error)
}

// plain adapts resolvers that know a URL and a version.
func plain(f func() (string, string, error)) func() (builtinRelease, error) {
	return func() (builtinRelease, error) {
		u, v, err := f()
		return builtinRelease{url: u, version: v}, err
	}
}

func pageResolver(page, pattern string) func() (builtinRelease, error) {
	return plain(func() (string, string, error) {
		u, err := googlePageAsset(page, pattern)
		return u, versionFromURL(u), err
	})
}

func fixedResolver(url string) func() (builtinRelease, error) {
	return func() (builtinRelease, error) { return builtinRelease{url: url, version: "latest"}, nil }
}

func antigravityResolver(base string) func() (builtinRelease, error) {
	return plain(func() (string, string, error) {
		u, err := antigravityURL(base)
		return u, versionFromURL(u), err
	})
}

// jetbrainsResolver asks JetBrains' data service for the latest release of a
// product code (GO = GoLand, …), with the SHA-256 it publishes.
func jetbrainsResolver(code string) func() (builtinRelease, error) {
	return func() (builtinRelease, error) {
		data, err := fetchURLBytes("https://data.services.jetbrains.com/products/releases?code=" + code + "&latest=true&type=release")
		if err != nil {
			return builtinRelease{}, err
		}
		var d map[string][]struct {
			Version   string `json:"version"`
			Downloads map[string]struct {
				Link     string `json:"link"`
				Checksum string `json:"checksumLink"`
			} `json:"downloads"`
		}
		if json.Unmarshal(data, &d) != nil || len(d[code]) == 0 {
			return builtinRelease{}, fmt.Errorf("JetBrains did not list a release of %s", code)
		}
		key := map[string]string{"amd64": "linux", "arm64": "linuxARM64"}[runtime.GOARCH]
		rel := d[code][0]
		dl, ok := rel.Downloads[key]
		if !ok || !strings.HasPrefix(dl.Link, "https://") {
			return builtinRelease{}, fmt.Errorf("JetBrains has no %s download of %s %s", runtime.GOARCH, code, rel.Version)
		}
		out := builtinRelease{url: dl.Link, version: rel.Version}
		if strings.HasPrefix(dl.Checksum, "https://") {
			if sum, err := fetchURLBytes(dl.Checksum); err == nil {
				if f := strings.Fields(string(sum)); len(f) > 0 && regexp.MustCompile(`^[0-9a-fA-F]+$`).MatchString(f[0]) {
					out.sha256 = strings.ToLower(f[0])
				}
			}
		}
		return out, nil
	}
}

// beeperLink follows Beeper's download link to the versioned file.
var beeperLink = func() (string, error) {
	resp, err := http.Head("https://api.beeper.com/desktop/download/linux/" + map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH] + "/stable/com.automattic.beeper.desktop")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Beeper's download link answered %s", resp.Status)
	}
	return resp.Request.URL.String(), nil
}

func resolveBeeper() (builtinRelease, error) {
	u, err := beeperLink()
	return builtinRelease{url: u, version: versionFromURL(u)}, err
}

var builtinEntries = []builtinEntry{
	{hub: "google", name: "antigravity", title: "Antigravity", desc: "Google Antigravity — agentic desktop app for launching, guiding and monitoring AI agents", resolve: antigravityResolver("Antigravity.tar.gz")},
	{hub: "google", name: "antigravity-ide", title: "Antigravity IDE", desc: "Google Antigravity IDE — standalone AI-first code editor with integrated agent panels", resolve: antigravityResolver("Antigravity IDE.tar.gz")},
	{hub: "google", name: "android-studio", title: "Android Studio", desc: "Android Studio — the official IDE for Android app development, with Gemini", archs: []string{"amd64"}, resolve: pageResolver("https://developer.android.com/studio", `https://[^"]*linux[^"]*\.tar\.gz`)},
	{hub: "google", name: "chrome-for-testing", title: "Chrome for Testing", desc: "Chrome for Testing — stable-channel Chrome build for automated testing (portable zip)", resolve: plain(resolveChromeForTesting)},
	{hub: "google", name: "chromium", title: "Chromium", desc: "Chromium — continuous snapshot builds of the open-source browser behind Chrome", archs: []string{"amd64"}, resolve: plain(resolveChromiumSnapshot)},
	{hub: "google", name: "flutter", desc: "Flutter SDK — Google's UI toolkit for building natively compiled multi-platform apps", cli: true, bins: []string{"flutter", "dart"}, archs: []string{"amd64", "arm64"}, resolve: plain(resolveFlutter)},
	{hub: "google", name: "dart-sdk", desc: "Dart SDK — the Dart language compiler and tooling (stable channel)", cli: true, bins: []string{"dart"}, archs: []string{"amd64", "arm64"}, resolve: plain(resolveDart)},
	{hub: "google", name: "android-platform-tools", desc: "Android SDK Platform-Tools — adb and fastboot", cli: true, bins: []string{"adb", "fastboot"}, archs: []string{"amd64"}, resolve: fixedResolver("https://dl.google.com/android/repository/platform-tools-latest-linux.zip")},
	{hub: "google", name: "android-cmdline-tools", desc: "Android SDK Command-line Tools — sdkmanager and avdmanager", cli: true, bins: []string{"sdkmanager", "avdmanager"}, resolve: fixedResolver("https://dl.google.com/android/repository/commandlinetools-linux_latest.zip")},
	{hub: "google", name: "google-cloud-sdk", desc: "Google Cloud SDK — gcloud, gsutil and bq command-line tools", cli: true, bins: []string{"gcloud", "gsutil", "bq"}, resolve: fixedResolver("https://dl.google.com/dl/cloudsdk/channels/rapid/google-cloud-sdk.tar.gz")},

	{hub: "jetbrains", name: "intellij-idea", title: "IntelliJ IDEA", desc: "JetBrains IntelliJ IDEA — the IDE for Java and Kotlin", resolve: jetbrainsResolver("IIU")},
	{hub: "jetbrains", name: "pycharm", title: "PyCharm", desc: "JetBrains PyCharm — the Python IDE", resolve: jetbrainsResolver("PCP")},
	{hub: "jetbrains", name: "webstorm", title: "WebStorm", desc: "JetBrains WebStorm — the JavaScript and TypeScript IDE", resolve: jetbrainsResolver("WS")},
	{hub: "jetbrains", name: "goland", title: "GoLand", desc: "JetBrains GoLand — the Go IDE", resolve: jetbrainsResolver("GO")},
	{hub: "jetbrains", name: "rider", title: "Rider", desc: "JetBrains Rider — the .NET and game development IDE", resolve: jetbrainsResolver("RD")},
	{hub: "jetbrains", name: "clion", title: "CLion", desc: "JetBrains CLion — the C and C++ IDE", resolve: jetbrainsResolver("CL")},
	{hub: "jetbrains", name: "phpstorm", title: "PhpStorm", desc: "JetBrains PhpStorm — the PHP IDE", resolve: jetbrainsResolver("PS")},
	{hub: "jetbrains", name: "rubymine", title: "RubyMine", desc: "JetBrains RubyMine — the Ruby and Rails IDE", resolve: jetbrainsResolver("RM")},
	{hub: "jetbrains", name: "datagrip", title: "DataGrip", desc: "JetBrains DataGrip — the IDE for databases and SQL", resolve: jetbrainsResolver("DG")},
	{hub: "jetbrains", name: "rustrover", title: "RustRover", desc: "JetBrains RustRover — the Rust IDE", resolve: jetbrainsResolver("RR")},
	{hub: "jetbrains", name: "dataspell", title: "DataSpell", desc: "JetBrains DataSpell — the IDE for data analysis", resolve: jetbrainsResolver("DS")},
	{hub: "jetbrains", name: "jetbrains-toolbox", title: "JetBrains Toolbox", desc: "JetBrains Toolbox App — installs, updates and opens JetBrains IDEs", resolve: jetbrainsResolver("TBA")},

	{hub: "brunton", name: "viber", title: "Viber", desc: "Viber — calls and messages, from Rakuten Viber's own download", archs: []string{"amd64"}, resolve: fixedResolver("https://download.cdn.viber.com/desktop/Linux/viber.AppImage")},
	{hub: "brunton", name: "beeper", title: "Beeper", desc: "Beeper by Automattic — all your chats in one app", archs: []string{"amd64", "arm64"}, resolve: resolveBeeper},
}

// builtinIn finds an entry by hub ("" = any) and name.
func builtinIn(hub, name string) *builtinEntry {
	for i := range builtinEntries {
		if (hub == "" || builtinEntries[i].hub == hub) && strings.EqualFold(builtinEntries[i].name, name) {
			return &builtinEntries[i]
		}
	}
	return nil
}

func isBuiltinHub(h string) bool { return h == "google" || h == "jetbrains" || h == "brunton" }

func loadBuiltinCatalogs() []catalogApp {
	var out []catalogApp
	for _, e := range builtinEntries {
		if e.archs != nil {
			ok := false
			for _, a := range e.archs {
				if a == runtime.GOARCH {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, catalogApp{
			Name:        e.name,
			Description: e.desc,
			Catalog:     e.hub,
			CLI:         e.cli,
			Bins:        e.bins,
		})
	}
	return out
}

func resolveBuiltin(hub, name string) (builtinRelease, error) {
	e := builtinIn(hub, name)
	if e == nil {
		return builtinRelease{}, fmt.Errorf("unknown %s catalog entry %q", hub, name)
	}
	return e.resolve()
}

func loadCatalogs(refresh bool) []catalogApp {
	apps := append(loadOfficialCatalog(refresh), loadAMCatalog(refresh)...)
	return append(apps, loadBuiltinCatalogs()...)
}

// hubs, in order of preference when the same name is in several: the curated
// ones go straight to the vendor, so they win over the feeds.
var hubs = []string{"brunton", "jetbrains", "official", "google", "am"}

func isValidHub(h string) bool {
	for _, x := range hubs {
		if x == h {
			return true
		}
	}
	return false
}

// hubList is the hubs in the order people meet them, for messages.
const hubList = "official, google, jetbrains, brunton, am"

// splitHubName splits "hub:name"; ok is false when a colon prefix is present
// but not a known hub.
func splitHubName(name string) (hub, base string, ok bool) {
	if i := strings.Index(name, ":"); i > 0 {
		h := strings.ToLower(name[:i])
		if !isValidHub(h) {
			return "", name, false
		}
		return h, name[i+1:], true
	}
	return "", name, true
}

// findCatalogAppIn matches by exact name (case-insensitive), within hub if one
// is given; preference otherwise follows hubs.
func findCatalogAppIn(apps []catalogApp, name, hub string) (catalogApp, bool) {
	rank := map[string]int{}
	for i, h := range hubs {
		rank[h] = len(hubs) - i
	}
	best := -1
	var found *catalogApp
	for i := range apps {
		if hub != "" && apps[i].Catalog != hub {
			continue
		}
		if strings.EqualFold(apps[i].Name, name) && rank[apps[i].Catalog] > best {
			best = rank[apps[i].Catalog]
			found = &apps[i]
		}
	}
	if found != nil {
		return *found, true
	}
	return catalogApp{}, false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func cmdSearch(query string, refresh bool, hub string) {
	apps := loadCatalogs(refresh)
	if len(apps) == 0 {
		die("no catalogs available (network problem?)")
	}
	if hub != "" {
		var filtered []catalogApp
		for _, a := range apps {
			if a.Catalog == hub {
				filtered = append(filtered, a)
			}
		}
		apps = filtered
	}
	q := strings.ToLower(query)
	type scored struct {
		app   catalogApp
		score int
	}
	var matches []scored
	for _, a := range apps {
		n := strings.ToLower(a.Name)
		score := 0
		switch {
		case n == q:
			score = 4
		case strings.HasPrefix(n, q):
			score = 3
		case strings.Contains(n, q):
			score = 2
		case strings.Contains(strings.ToLower(a.Description), q):
			score = 1
		}
		if score > 0 {
			matches = append(matches, scored{a, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].app.Name < matches[j].app.Name
	})
	if len(matches) == 0 {
		if jsonMode {
			jsonResult = []any{}
		} else {
			info("No apps matching '%s'.", query)
		}
		return
	}
	if jsonMode {
		out := []map[string]string{}
		for _, m := range matches {
			out = append(out, map[string]string{
				"name": m.app.Name, "catalog": m.app.Catalog, "description": m.app.Description,
			})
		}
		jsonResult = out
		return
	}
	info("%s", paint("1", fmt.Sprintf("%-28s %-9s %s", "NAME", "CATALOG", "DESCRIPTION")))
	const limit = 40
	for i, m := range matches {
		if i >= limit {
			info("… %d more — refine your query", len(matches)-limit)
			break
		}
		info("%-28s %-9s %s", truncate(m.app.Name, 28), m.app.Catalog, truncate(m.app.Description, 60))
	}
	info("\n%d match(es). Details: brunton info <name> · Install: brunton add <name>", len(matches))
	info("official = appimage.github.io (tested) · google, jetbrains, brunton = built into Brunton, straight from the vendor · am = AM community database (may be unofficial)")
}

// --- release resolution ---

type catalogAsset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"` // published by the source, if it does
}

type catalogRelease struct {
	Version string         `json:"version"`
	Assets  []catalogAsset `json:"assets"`
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"` // "sha256:…"
	} `json:"assets"`
}

func githubAPI(url string) ([]byte, int, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "brunton/"+version)
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return body, resp.StatusCode, err
}

// archOK rejects AppImage assets built for other architectures.
func archOK(name string) bool {
	n := strings.ToLower(name)
	var other []string
	switch runtime.GOARCH {
	case "amd64":
		other = []string{"aarch64", "arm64", "armv7", "armhf", "armel", "i386", "i686", "-386"}
	case "arm64":
		other = []string{"x86_64", "amd64", "armhf", "armel", "i386", "i686", "-386"}
	case "386":
		other = []string{"x86_64", "amd64", "aarch64", "arm64", "armv7", "armhf", "armel"}
	default:
		return true
	}
	for _, o := range other {
		if strings.Contains(n, o) {
			return false
		}
	}
	if runtime.GOARCH == "amd64" && strings.Contains(n, "x86") && !strings.Contains(n, "x86_64") {
		return false
	}
	return true
}

func assetsFromRelease(rel ghRelease) *catalogRelease { return assetsOfKind(rel, ".appimage") }

// assetsOfKind keeps this machine's release files that end in suffix.
func assetsOfKind(rel ghRelease, suffix string) *catalogRelease {
	out := &catalogRelease{Version: rel.TagName}
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), suffix) && archOK(a.Name) {
			out.Assets = append(out.Assets, catalogAsset{Name: a.Name, URL: a.URL, Size: a.Size, SHA256: strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))})
		}
	}
	return out
}

func resolveGitHubRelease(repo string) (*catalogRelease, error) {
	return resolveGitHubReleaseOf(repo, ".appimage")
}

func resolveGitHubReleaseOf(repo, suffix string) (*catalogRelease, error) {
	body, status, err := githubAPI("https://api.github.com/repos/" + repo + "/releases/latest")
	if err != nil {
		return nil, err
	}
	if status == 403 || status == 429 {
		return nil, fmt.Errorf("GitHub API rate limit reached — set GITHUB_TOKEN for a higher quota")
	}
	if status == 404 {
		// no "latest" release (prereleases only, or none): try the release list
		body, status, err = githubAPI("https://api.github.com/repos/" + repo + "/releases?per_page=1")
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("GitHub API HTTP %d for %s", status, repo)
		}
		var list []ghRelease
		if json.Unmarshal(body, &list) != nil || len(list) == 0 {
			return nil, fmt.Errorf("no GitHub releases found for %s", repo)
		}
		return assetsOfKind(list[0], suffix), nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("GitHub API HTTP %d for %s", status, repo)
	}
	var rel ghRelease
	if json.Unmarshal(body, &rel) != nil {
		return nil, fmt.Errorf("malformed GitHub release response for %s", repo)
	}
	return assetsOfKind(rel, suffix), nil
}

var (
	// AM scripts declare SITE="owner/repo"; multi-variant scripts use
	// SITE1/SITE2/… (first = official upstream) with an interactive menu
	// that we never run.
	amSiteRe = regexp.MustCompile(`SITE\d*=["']?([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	amURLRe  = regexp.MustCompile(`https?://[^\s"'<>()]+\.AppImage`)
)

func resolveCatalogApp(a catalogApp) (*catalogRelease, error) {
	if isBuiltinHub(a.Catalog) {
		rel, err := resolveBuiltin(a.Catalog, a.Name)
		if err != nil {
			return nil, err
		}
		return &catalogRelease{Version: rel.version, Assets: []catalogAsset{{Name: filepath.Base(rel.url), URL: rel.url, SHA256: rel.sha256}}}, nil
	}
	repo := a.GitHub
	if repo == "" && a.Catalog == "am" {
		// AM install scripts declare SITE="owner/repo"; never execute them
		req, err := http.NewRequest(http.MethodGet, amBaseURL+archSuffix()+"/"+a.Name, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "brunton/"+version)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("AM install script unavailable (HTTP %s)", resp.Status)
		}
		script, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		if m := amSiteRe.FindSubmatch(script); m != nil {
			repo = string(m[1])
		} else if urls := amURLRe.FindAll(script, -1); len(urls) > 0 {
			rel := &catalogRelease{}
			for _, u := range urls {
				s := string(u)
				rel.Assets = append(rel.Assets, catalogAsset{Name: filepath.Base(s), URL: s})
			}
			return rel, nil
		} else {
			return nil, fmt.Errorf("AM builds this app via script; no direct AppImage URL to install")
		}
	}
	if repo != "" {
		return resolveGitHubRelease(repo)
	}
	if a.DownloadPage != "" {
		return nil, fmt.Errorf("upstream download page only: %s — pick the .AppImage there, then: brunton add <url>", a.DownloadPage)
	}
	return nil, fmt.Errorf("no resolvable source for %s", a.Name)
}

// pickAsset prefers the asset whose name resembles the app name.
func pickAsset(assets []catalogAsset, appName string) catalogAsset {
	norm := func(s string) string {
		return nonSlug.ReplaceAllString(strings.ToLower(s), "")
	}
	want := norm(appName)
	for _, a := range assets {
		if want != "" && strings.Contains(norm(a.Name), want) {
			return a
		}
	}
	return assets[0]
}

func printCatalogApp(a catalogApp, rel *catalogRelease, resolveErr error) {
	info("%s (%s catalog)", a.Name, a.Catalog)
	if a.Description != "" {
		info("  description : %s", a.Description)
	}
	if a.Author != "" {
		info("  author      : %s", a.Author)
	}
	if a.License != "" {
		info("  license     : %s", a.License)
	}
	if len(a.Categories) > 0 {
		info("  categories  : %s", strings.Join(a.Categories, ", "))
	}
	if a.GitHub != "" {
		info("  source repo : https://github.com/%s", a.GitHub)
	}
	if a.DownloadPage != "" {
		info("  download    : %s", a.DownloadPage)
	}
	if rel != nil {
		if rel.Version != "" {
			info("  version     : %s", rel.Version)
		}
		for _, as := range rel.Assets {
			if as.Size > 0 {
				info("  asset       : %s (%s)", as.URL, humanSize(as.Size))
			} else {
				info("  asset       : %s", as.URL)
			}
		}
	} else if resolveErr != nil {
		info("  resolve     : %v", resolveErr)
	}
	if a.Catalog == "am" {
		info("  note        : AM community catalog — builds may be unofficial; check the source")
	}
}

func stdinIsTTY() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func cmdInstallCatalog(name string, force, yes bool, hub string) {
	prefixHub, base, ok := splitHubName(name)
	if !ok {
		die("unknown hub in '%s' (valid hubs: %s)", name, hubList)
	}
	if hub != "" && prefixHub != "" && hub != prefixHub {
		die("conflicting hubs: '%s' prefix vs --source=%s", name, hub)
	}
	if hub == "" {
		hub = prefixHub
	}
	a, found := findCatalogAppIn(loadCatalogs(false), base, hub)
	if !found {
		if hub != "" {
			die("no entry '%s' in the %s catalog (try: brunton search %s)", base, hub, base)
		}
		die("no catalog entry matching '%s' (try: brunton search %s)", base, base)
	}
	rel, err := resolveCatalogApp(a)
	if err != nil {
		die("cannot resolve %s: %v", a.Name, err)
	}
	if len(rel.Assets) == 0 {
		die("no %s AppImage assets found for %s (version %s)", archSuffix(), a.Name, rel.Version)
	}
	best := pickAsset(rel.Assets, a.Name)
	printCatalogApp(a, rel, nil)
	info("")
	info("Will install from: %s", best.URL)
	if !yes {
		if jsonMode || !stdinIsTTY() {
			die("refusing non-interactive install by name; re-run with --yes")
		}
		fmt.Print("Proceed? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
		default:
			setInstallOutcome("aborted", nil)
			info("Aborted.")
			return
		}
	}
	workdir, err := os.MkdirTemp("", "brunton-dl-")
	if err != nil {
		die("%v", err)
	}
	defer os.RemoveAll(workdir)
	path := downloadFileChecked(best.URL, workdir, best.SHA256)
	cmdInstallDispatch(path, force, best.URL, a.Catalog, a.Name, rel.Version, a.Name)
}

// ---------------------------------------------------------------------------
// tar.gz bundled apps (Google-style: Antigravity, Android Studio, …)
// ---------------------------------------------------------------------------

// staysInside resolves the slash-separated rel against root the way the kernel
// would, following symlinks already on disk, and reports whether it ever
// leaves root. A lexical check is not enough: with x → ../../.. inside a/b/c,
// "a/b/c/x/.." cleans to "a/b/c" but really is root's parent. Components that
// do not exist yet are taken literally.
func staysInside(root, rel string) bool {
	if filepath.IsAbs(rel) {
		return false
	}
	var cur []string
	pending := strings.Split(rel, "/")
	for hops := 0; len(pending) > 0; {
		c := pending[0]
		pending = pending[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			if len(cur) == 0 {
				return false
			}
			cur = cur[:len(cur)-1]
			continue
		}
		p := filepath.Join(root, filepath.Join(cur...), c)
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if hops++; err != nil || filepath.IsAbs(link) || hops > 40 {
				return false
			}
			pending = append(strings.Split(link, "/"), pending...)
			continue
		}
		cur = append(cur, c)
	}
	return true
}

// extractDir creates directory name under root, unless it would land outside.
func extractDir(root, name string) {
	if filepath.IsLocal(name) && staysInside(root, name) {
		_ = os.MkdirAll(filepath.Join(root, name), 0o755)
	}
}

// extractTarget prepares the path for archive entry name: creates its parent
// and clears any file or link already there (writing through an existing link
// could land anywhere). ok is false for entries that would leave root.
func extractTarget(root, name string) (target string, ok bool) {
	name = filepath.Clean(name)
	if name == "." || !filepath.IsLocal(name) || !staysInside(root, filepath.Dir(name)) {
		return "", false
	}
	target = filepath.Join(root, name)
	_ = os.MkdirAll(filepath.Dir(target), 0o755)
	if st, err := os.Lstat(target); err == nil && !st.IsDir() {
		_ = os.Remove(target)
	}
	return target, true
}

// extractSymlink creates a symlink entry if it resolves within root.
func extractSymlink(root, name, link string) {
	if filepath.IsAbs(link) || !staysInside(root, filepath.Dir(filepath.Clean(name))+"/"+link) {
		return
	}
	if target, ok := extractTarget(root, name); ok {
		_ = os.Symlink(link, target)
	}
}

// extractTarGz safely extracts a .tar.gz: no absolute paths, no ".." escapes,
// symlinks/hardlinks only within the extraction root, total size capped.
func extractTarGz(path, workdir string) string {
	f, err := os.Open(path)
	if err != nil {
		die("%v", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		die("not a valid gzip stream: %v", err)
	}
	defer gz.Close()
	root := filepath.Join(workdir, "extracted")
	if err := os.MkdirAll(root, 0o755); err != nil {
		die("%v", err)
	}
	var total int64
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			die("corrupt tar archive: %v", err)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			extractDir(root, hdr.Name)
		case tar.TypeReg:
			target, ok := extractTarget(root, hdr.Name)
			if !ok {
				continue
			}
			total += hdr.Size
			if total > 8<<30 {
				die("tar archive exceeds 8 GB extracted-size safety cap")
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, hdr.FileInfo().Mode().Perm())
			if err != nil {
				die("cannot extract %s: %v", hdr.Name, err)
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				die("cannot extract %s: %v", hdr.Name, err)
			}
			out.Close()
		case tar.TypeSymlink:
			extractSymlink(root, hdr.Name, hdr.Linkname)
		case tar.TypeLink:
			src := filepath.Join(root, filepath.Clean(hdr.Linkname))
			if !filepath.IsLocal(hdr.Linkname) || !staysInside(root, hdr.Linkname) || !fileExists(src) {
				continue
			}
			if target, ok := extractTarget(root, hdr.Name); ok {
				_ = os.Link(src, target)
			}
		}
	}
	sanitizeTree(root)
	return root
}

// extractZip safely extracts a zip archive (same guards as extractTarGz).
func extractZip(path, workdir string) string {
	zr, err := zip.OpenReader(path)
	if err != nil {
		die("not a valid zip archive: %v", err)
	}
	defer zr.Close()
	root := filepath.Join(workdir, "extracted")
	if err := os.MkdirAll(root, 0o755); err != nil {
		die("%v", err)
	}
	var total int64
	for _, zf := range zr.File {
		mode := zf.Mode()
		switch {
		case mode.IsDir():
			extractDir(root, zf.Name)
		case mode&os.ModeSymlink != 0:
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			linkBytes, _ := io.ReadAll(io.LimitReader(rc, 4096))
			rc.Close()
			extractSymlink(root, zf.Name, string(linkBytes))
		default:
			target, ok := extractTarget(root, zf.Name)
			if !ok {
				continue
			}
			total += int64(zf.UncompressedSize64)
			if total > 8<<30 {
				die("zip archive exceeds 8 GB extracted-size safety cap")
			}
			rc, err := zf.Open()
			if err != nil {
				die("cannot extract %s: %v", zf.Name, err)
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
			if err != nil {
				rc.Close()
				die("cannot extract %s: %v", zf.Name, err)
			}
			if _, err := io.Copy(out, rc); err != nil {
				out.Close()
				rc.Close()
				die("cannot extract %s: %v", zf.Name, err)
			}
			out.Close()
			rc.Close()
		}
	}
	sanitizeTree(root)
	return root
}

// sanitizeTree removes symlinks that escape the root: from external extraction
// tools, or links that only became escaping through later archive entries.
func sanitizeTree(root string) {
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		if rel, err := filepath.Rel(root, p); err != nil || !staysInside(root, rel) {
			_ = os.Remove(p)
		}
		return nil
	})
}

// extractTarXz uses the system tar (Go's stdlib has no xz decoder). tar and
// xz are optional helpers, like update-desktop-database; most distros ship
// them. The result is sanitized afterwards.
func extractTarXz(path, workdir string) string {
	if _, err := exec.LookPath("tar"); err != nil {
		die("tar.xz support requires the system 'tar' command (with xz support)")
	}
	root := filepath.Join(workdir, "extracted")
	if err := os.MkdirAll(root, 0o755); err != nil {
		die("%v", err)
	}
	cmd := exec.Command("tar", "-xJf", path, "-C", root)
	if out, err := cmd.CombinedOutput(); err != nil {
		die("tar.xz extraction failed (is xz-utils installed?): %v\n%s", err, strings.TrimSpace(string(out)))
	}
	sanitizeTree(root)
	return root
}

// extractArchive dispatches on content magic.
func extractArchive(path, workdir string) string {
	switch fileKind(path) {
	case "targz":
		return extractTarGz(path, workdir)
	case "tarxz":
		return extractTarXz(path, workdir)
	case "zip":
		return extractZip(path, workdir)
	}
	die("unsupported archive format: %s", filepath.Base(path))
	return ""
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm())
		default:
			return copyFile(p, target, info.Mode().Perm())
		}
	})
}

// moveTree renames when possible, copies across devices otherwise (/tmp may
// be tmpfs while the install dir is on disk).
func moveTree(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

type tarAppInfo struct {
	root    string // app root inside the extraction dir
	binary  string // absolute path to the launcher/binary
	name    string
	version string
	icon    string // absolute path to an icon file ("" if none)
	desktop string // bundled .desktop path, if any
	wmClass string // window class declared by the app, if any
}

var tarArchSuffixRe = regexp.MustCompile(`[-_](x86_64|amd64|x64|arm64|aarch64|i686|linux64|linux-x64|linux_x64|linux|Linux)([-_.].*)?$`)
var tarVersionSuffixRe = regexp.MustCompile(`[-_.]v?\d+\.\d+.*$`)

func findTarBinary(root, name string) string {
	slug := slugify(name)
	isExec := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
	}
	excluded := func(n string) bool {
		return n == "chrome-sandbox" || n == "chrome_crashpad_handler" ||
			strings.Contains(n, ".so") || strings.HasPrefix(n, "lib")
	}
	var rootExecs, rootMatch []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		if !isExec(p) || excluded(e.Name()) {
			continue
		}
		rootExecs = append(rootExecs, p)
		if slug != "" && (strings.Contains(strings.ToLower(e.Name()), slug) ||
			(len(e.Name()) >= 4 && strings.Contains(slug, strings.ToLower(e.Name())))) {
			rootMatch = append(rootMatch, p)
		}
	}
	if len(rootMatch) > 0 {
		return rootMatch[0]
	}
	// IntelliJ platform (Android Studio): bin/<launcher>.sh
	binDir := filepath.Join(root, "bin")
	if sh, _ := filepath.Glob(filepath.Join(binDir, "*.sh")); len(sh) > 0 {
		for _, s := range sh {
			// either way round: "android-studio" ↔ studio.sh
			base := strings.TrimSuffix(strings.ToLower(filepath.Base(s)), ".sh")
			if slug != "" && (strings.Contains(base, slug) || len(base) >= 4 && strings.Contains(slug, base)) {
				return s
			}
		}
		return sh[0]
	}
	if len(rootExecs) > 0 {
		return rootExecs[0]
	}
	if b := filepath.Join(binDir, slug); isExec(b) {
		return b
	}
	return ""
}

func findTarIcon(root, name, desktop string) string {
	var candidates []string
	add := func(pattern string) {
		m, _ := filepath.Glob(pattern)
		candidates = append(candidates, m...)
	}
	if desktop != "" {
		if d := parseDesktop(desktop); d != nil {
			if icon := d.get("Desktop Entry", "Icon", ""); icon != "" && !filepath.IsAbs(icon) {
				add(filepath.Join(root, icon+".png"))
				add(filepath.Join(root, icon+".svg"))
				add(filepath.Join(root, "bin", icon+".png"))
				add(filepath.Join(root, "usr", "share", "icons", "hicolor", "*", "apps", icon+".*"))
				add(filepath.Join(root, "share", "icons", "hicolor", "*", "apps", icon+".*"))
			}
		}
	}
	slug := slugify(name)
	add(filepath.Join(root, "resources", "app", "resources", "linux", "*.png"))
	add(filepath.Join(root, "bin", "*.png"))
	add(filepath.Join(root, "*.png"))
	add(filepath.Join(root, "*.svg"))
	add(filepath.Join(root, "usr", "share", "icons", "hicolor", "*", "apps", "*"))
	add(filepath.Join(root, "share", "icons", "hicolor", "*", "apps", "*"))
	if fileExists(filepath.Join(root, ".DirIcon")) {
		candidates = append(candidates, filepath.Join(root, ".DirIcon"))
	}
	var best string
	var bestScore int
	for _, c := range candidates {
		ext := strings.ToLower(filepath.Ext(c))
		if ext != ".png" && ext != ".svg" && ext != ".xpm" && filepath.Base(c) != ".DirIcon" {
			continue
		}
		score := 1
		if slug != "" && strings.Contains(strings.ToLower(filepath.Base(c)), slug) {
			score += 4
		}
		if ext == ".svg" {
			score += 2
		} else if w, h, ok := pngSize(c); ok && w == h {
			score += w / 128 // prefer larger icons
		}
		if score > bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

func analyzeTarApp(extractRoot, origName string) tarAppInfo {
	root := extractRoot
	entries, _ := os.ReadDir(extractRoot)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	if len(entries) == 1 && len(dirs) == 1 {
		root = filepath.Join(extractRoot, dirs[0])
	}
	ti := tarAppInfo{root: root}

	var productName, productVersion string
	// IntelliJ platform (Android Studio & friends)
	if data, err := os.ReadFile(filepath.Join(root, "product-info.json")); err == nil {
		var pi struct {
			Name        string `json:"name"`
			Version     string `json:"version"`
			SvgIconPath string `json:"svgIconPath"`
			Launch      []struct {
				OS             string `json:"os"`
				LauncherPath   string `json:"launcherPath"`
				StartupWMClass string `json:"startupWmClass"`
			} `json:"launch"`
		}
		if json.Unmarshal(data, &pi) == nil {
			productName, productVersion = pi.Name, pi.Version
			if pi.SvgIconPath != "" && fileExists(filepath.Join(root, pi.SvgIconPath)) {
				ti.icon = filepath.Join(root, pi.SvgIconPath)
			}
			for _, l := range pi.Launch {
				if strings.EqualFold(l.OS, "Linux") && filepath.IsLocal(l.LauncherPath) && fileExists(filepath.Join(root, l.LauncherPath)) {
					ti.binary, ti.wmClass = filepath.Join(root, l.LauncherPath), l.StartupWMClass
					break
				}
			}
		}
	}
	// VS Code-style product.json
	for _, pj := range []string{"product.json", filepath.Join("resources", "app", "product.json")} {
		if data, err := os.ReadFile(filepath.Join(root, pj)); err == nil {
			var p struct {
				NameLong  string `json:"nameLong"`
				NameShort string `json:"nameShort"`
				Version   string `json:"version"`
			}
			if json.Unmarshal(data, &p) == nil {
				if productName == "" {
					productName = p.NameLong
					if productName == "" {
						productName = p.NameShort
					}
				}
				if productVersion == "" {
					productVersion = p.Version
				}
			}
		}
	}
	// Electron asar: package.json + root icon
	if a, err := openAsar(filepath.Join(root, "resources", "app.asar")); err == nil {
		if _, n := a.find("package.json"); n != nil {
			if data, err := a.read(n); err == nil {
				var pkg struct {
					ProductName string `json:"productName"`
					Name        string `json:"name"`
					Version     string `json:"version"`
				}
				if json.Unmarshal(data, &pkg) == nil {
					if productName == "" {
						productName = pkg.ProductName
						if productName == "" {
							productName = pkg.Name
						}
					}
					if productVersion == "" {
						productVersion = pkg.Version
					}
				}
			}
		}
		if ti.icon == "" {
			for _, cand := range []string{"icon.png", "icon.svg"} {
				if _, n := a.find(cand); n != nil {
					if data, err := a.read(n); err == nil {
						iconPath := filepath.Join(extractRoot, "brunton-icon"+filepath.Ext(cand))
						if os.WriteFile(iconPath, data, 0o644) == nil {
							ti.icon = iconPath
						}
					}
					break
				}
			}
		}
		a.close()
	}
	if productVersion == "" {
		if data, err := os.ReadFile(filepath.Join(root, "version")); err == nil {
			productVersion = strings.TrimSpace(string(data))
		}
	}
	if productName == "" {
		base := filepath.Base(root)
		if base == "extracted" {
			base = strings.TrimSuffix(origName, ".tar.gz")
		}
		base = tarArchSuffixRe.ReplaceAllString(base, "")
		base = tarVersionSuffixRe.ReplaceAllString(base, "")
		productName = strings.NewReplacer("-", " ", "_", " ").Replace(base)
	}
	ti.name = strings.TrimSpace(productName)
	ti.version = productVersion

	for _, pattern := range []string{
		filepath.Join(root, "*.desktop"),
		filepath.Join(root, "usr", "share", "applications", "*.desktop"),
		filepath.Join(root, "share", "applications", "*.desktop"),
	} {
		if m, _ := filepath.Glob(pattern); len(m) > 0 {
			ti.desktop = m[0]
			break
		}
	}
	if ti.desktop != "" {
		if d := parseDesktop(ti.desktop); d != nil {
			if n := d.get("Desktop Entry", "Name", ""); n != "" {
				ti.name = n
			}
		}
	}
	if ti.binary == "" {
		ti.binary = findTarBinary(root, ti.name)
	}
	if ti.icon == "" || !fileExists(ti.icon) {
		ti.icon = findTarIcon(root, ti.name, ti.desktop)
	}
	return ti
}

// installIconFile installs a single icon file into the user hicolor theme.
func installIconFile(src, appID string) (string, []string) {
	ext := strings.ToLower(filepath.Ext(src))
	if ext != ".png" && ext != ".svg" && ext != ".xpm" {
		return "", nil
	}
	sizeDir := iconSizeDir(src)
	destDir := filepath.Join(iconsDir(), sizeDir, "apps")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		die("cannot create icon dir: %v", err)
	}
	dest := filepath.Join(destDir, appID+ext)
	if err := copyFile(src, dest, 0o644); err != nil {
		die("cannot install icon: %v", err)
	}
	ensureIconTheme()
	rel, _ := filepath.Rel(iconsDir(), dest)
	return appID, []string{rel}
}

// usernsRestricted reports whether AppArmor blocks unprivileged user
// namespaces (stock Ubuntu 24.04+), which breaks Electron's sandbox for
// rootless installs. Checked at install time to decide the launcher form.
func usernsRestricted() bool {
	data, err := os.ReadFile("/proc/sys/kernel/apparmor_restrict_unprivileged_userns")
	return err == nil && strings.TrimSpace(string(data)) == "1"
}

func cmdInstallBundle(path string, force bool, sourceURL, catalog, catalogID, versionHint, nameHint string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		die("%v", err)
	}
	info("Installing %s …", filepath.Base(abs))
	digest := sha256Of(abs)

	workdir, err := os.MkdirTemp("", "brunton-tar-")
	if err != nil {
		die("%v", err)
	}
	defer os.RemoveAll(workdir)

	extractRoot := extractArchive(abs, workdir)
	ti := analyzeTarApp(extractRoot, filepath.Base(abs))
	if nameHint != "" {
		ti.name = nameHint
	}
	if ti.name == "" || ti.binary == "" {
		die("could not identify an app name/launcher inside %s", filepath.Base(abs))
	}
	appID := slugify(ti.name)
	ver := ti.version
	// For URL installs prefer the vendor-published release version from the
	// URL: internal metadata can be an engine version (Antigravity IDE's
	// product.json says 1.107.0 = VS Code base, while Google ships 2.10.0).
	if sourceURL != "" {
		if u, err := url.Parse(sourceURL); err == nil {
			if uv := versionRe.FindString(u.Path); uv != "" {
				if core := regexp.MustCompile(`^\d+\.\d+(?:\.\d+){0,2}`).FindString(uv); core != "" {
					ver = core
				}
			}
		}
	}
	if ver == "" {
		ver = versionHint
	}
	if ver == "" {
		ver = guessVersion(nil, abs)
	}
	desktopStem := appID
	if ti.desktop != "" {
		desktopStem = strings.TrimSuffix(filepath.Base(ti.desktop), ".desktop")
	}

	var existingMeta *metadata
	for _, app := range installedApps() {
		if app.meta.ID == appID || app.meta.DesktopSource == desktopStem || app.meta.SHA256 == digest {
			existingMeta = app.meta
			break
		}
	}
	if existingMeta != nil {
		appID = existingMeta.ID
	}
	if existingMeta != nil && existingMeta.SHA256 == digest && !force {
		if sourceURL != "" && existingMeta.SourceURL != sourceURL {
			existingMeta.SourceURL = sourceURL
			data, _ := json.MarshalIndent(existingMeta, "", "  ")
			_ = os.WriteFile(filepath.Join(appsRoot(), existingMeta.ID, metaFile), append(data, '\n'), 0o644)
		}
		setInstallOutcome("current", existingMeta)
		info("%s %s is already installed (identical file). Nothing to do.", ti.name, ver)
		return
	}

	appDir := filepath.Join(appsRoot(), appID)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		die("cannot create app dir: %v", err)
	}
	// preserve the icon before the app tree is moved out of the temp dir
	if ti.icon != "" && fileExists(ti.icon) {
		iconCopy := filepath.Join(workdir, "brunton-icon"+filepath.Ext(ti.icon))
		if copyFile(ti.icon, iconCopy, 0o644) == nil {
			ti.icon = iconCopy
		}
	}
	// place the app tree atomically: app.new → app (old kept until success)
	newApp := filepath.Join(appDir, "app.new")
	_ = os.RemoveAll(newApp)
	if err := moveTree(ti.root, newApp); err != nil {
		die("cannot install app files: %v", err)
	}
	appTree := filepath.Join(appDir, "app")
	oldApp := appTree + ".old"
	_ = os.RemoveAll(oldApp)
	if dirExists(appTree) {
		if err := os.Rename(appTree, oldApp); err != nil {
			die("cannot replace previous install: %v", err)
		}
	}
	if err := os.Rename(newApp, appTree); err != nil {
		die("cannot install app files: %v", err)
	}
	_ = os.RemoveAll(oldApp)
	removeOtherFormat(appDir, existingMeta, "tar", "")

	relBinary, _ := filepath.Rel(ti.root, ti.binary)
	binary := filepath.Join(appTree, relBinary)
	_ = os.Chmod(binary, 0o755)

	// Where AppArmor blocks unprivileged userns (stock Ubuntu 24.04+),
	// Electron's sandbox cannot work rootless; wrap the launcher with
	// ELECTRON_DISABLE_SANDBOX=1 (pattern from antigravity-user-installer).
	execTarget := binary
	if fileExists(filepath.Join(appTree, "chrome-sandbox")) && usernsRestricted() {
		wrapper := filepath.Join(appDir, "brunton-launch.sh")
		script := "#!/usr/bin/env bash\n" +
			"# Generated by brunton: AppArmor restricts unprivileged user namespaces\n" +
			"# here, so Electron's sandbox cannot work for this rootless install.\n" +
			"export ELECTRON_DISABLE_SANDBOX=1\n" +
			"exec " + quoteExecArg(binary) + " \"$@\"\n"
		if os.WriteFile(wrapper, []byte(script), 0o755) == nil {
			execTarget = wrapper
			info("  note: AppArmor userns restriction active — launcher disables the Electron sandbox")
		}
	}

	iconName, iconFiles := "", []string{}
	if ti.icon != "" && fileExists(ti.icon) {
		iconName, iconFiles = installIconFile(ti.icon, appID)
	}
	if iconName == "" {
		info("  warning: no icon found inside the archive")
	}

	var cp *desktopFile
	if ti.desktop != "" {
		cp = parseDesktop(ti.desktop)
	}
	if cp == nil {
		cp = &desktopFile{}
		de := cp.addSection("Desktop Entry")
		de.set("Type", "Application")
		de.set("Name", ti.name)
		de.set("Terminal", "false")
		de.set("Exec", "AppRun %U")
		if ti.wmClass != "" {
			de.set("StartupWMClass", ti.wmClass) // lets docks match the window to this entry
		}
		if fileExists(filepath.Join(appTree, "product-info.json")) ||
			fileExists(filepath.Join(appTree, "resources", "app.asar")) ||
			fileExists(filepath.Join(appTree, "chrome-sandbox")) {
			de.set("Categories", "Development;")
		} else {
			de.set("Categories", "Utility;")
		}
		info("  note: no .desktop file inside; generated one")
	}
	desktopDest := filepath.Join(applicationsDir(), appID+".desktop")
	writeDesktopEntry(cp, desktopDest, execTarget, appID, iconName, ver)
	validateDesktop(desktopDest)

	if err := os.MkdirAll(binDir(), 0o755); err != nil {
		die("cannot create bin dir: %v", err)
	}
	link := filepath.Join(binDir(), appID)
	if st, err := os.Lstat(link); err != nil {
		_ = os.Symlink(execTarget, link)
	} else if st.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(link)
		_ = os.Symlink(execTarget, link)
	} else {
		info("  warning: %s exists and is not a symlink; left untouched", link)
	}

	upd := detectUpdate(appTree, binary)
	installedAt := nowISO()
	if existingMeta != nil && existingMeta.InstalledAt != "" {
		installedAt = existingMeta.InstalledAt
	}
	if sourceURL == "" && existingMeta != nil {
		sourceURL = existingMeta.SourceURL
	}
	if catalog == "" && existingMeta != nil {
		catalog, catalogID = existingMeta.Catalog, existingMeta.CatalogID
	}
	sourcePath := abs
	if sourceURL != "" {
		sourcePath = ""
	}
	bundleFormat := "tar"
	if fileKind(abs) == "zip" {
		bundleFormat = "zip"
	}
	meta := metadata{
		ID:               appID,
		Name:             ti.name,
		Version:          ver,
		Format:           bundleFormat,
		Binary:           filepath.Join("app", relBinary),
		AppImageFilename: filepath.Base(abs),
		SourcePath:       sourcePath,
		SourceURL:        sourceURL,
		Catalog:          catalog,
		CatalogID:        catalogID,
		SHA256:           digest,
		DesktopSource:    desktopStem,
		Update:           &upd,
		Icons:            iconFiles,
		InstalledAt:      installedAt,
		UpdatedAt:        nowISO(),
		BruntonVersion:   version,
	}
	data, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(appDir, metaFile), append(data, '\n'), 0o644); err != nil {
		die("cannot write metadata: %v", err)
	}
	if existingMeta != nil {
		current := map[string]bool{}
		for _, rel := range iconFiles {
			current[rel] = true
		}
		for _, rel := range existingMeta.Icons {
			if !current[rel] {
				_ = os.Remove(filepath.Join(iconsDir(), rel))
			}
		}
	}
	refreshDatabases()

	action := "Installed"
	if existingMeta != nil {
		action = "Upgraded"
	}
	setInstallOutcome(strings.ToLower(action), &meta)
	if ver != "" {
		info("%s %s %s (%s bundle)", action, ti.name, ver, meta.Format)
	} else {
		info("%s %s (%s bundle)", action, ti.name, meta.Format)
	}
	info("  menu entry : %s", desktopDest)
	info("  app files  : %s", appDir)
	info("  binary     : %s", binary)
	info("  terminal   : %s", appID)
	info("  updates    : %s", upd.summary())
}

// ---------------------------------------------------------------------------
// metadata / install / upgrade
// ---------------------------------------------------------------------------

type metadata struct {
	ID               string      `json:"id"`
	Name             string      `json:"name"`
	Version          string      `json:"version"`
	Format           string      `json:"format,omitempty"` // "" / "appimage" | "tar" | "zip"
	Binary           string      `json:"binary,omitempty"` // tar apps: launcher path relative to app dir
	Bins             []string    `json:"bins,omitempty"`   // CLI/SDK: executables linked into ~/.local/bin
	AppImageFilename string      `json:"appimage_filename"`
	SourcePath       string      `json:"source_path"`
	SourceURL        string      `json:"source_url,omitempty"`
	Catalog          string      `json:"catalog,omitempty"`
	CatalogID        string      `json:"catalog_id,omitempty"`
	SHA256           string      `json:"sha256"`
	DesktopSource    string      `json:"desktop_source"`
	UpdateInfo       string      `json:"update_info"`
	Update           *updateInfo `json:"update,omitempty"`
	Icons            []string    `json:"icons"`
	InstalledAt      string      `json:"installed_at"`
	UpdatedAt        string      `json:"updated_at"`
	BruntonVersion   string      `json:"brunton_version"`
}

func (m *metadata) updateMethod() string {
	if m.Update != nil {
		return m.Update.Method
	}
	if m.UpdateInfo != "" {
		return "zsync"
	}
	return "manual"
}

func loadMeta(appDir string) *metadata {
	path := filepath.Join(appDir, metaFile)
	if !fileExists(path) {
		legacy := filepath.Join(appDir, legacyMetaFile)
		if fileExists(legacy) {
			_ = os.Rename(legacy, path) // migrate pre-rename install
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m metadata
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return &m
}

type installedApp struct {
	dir  string
	meta *metadata
}

func installedApps() []installedApp {
	var out []installedApp
	entries, err := os.ReadDir(appsRoot())
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(appsRoot(), e.Name())
		if m := loadMeta(dir); m != nil {
			out = append(out, installedApp{dir, m})
		}
	}
	return out
}

// resolveApp finds an installed app by id or (case-insensitive) name.
func findInstalled(name string) *installedApp {
	apps := installedApps()
	for _, a := range apps {
		if a.meta.ID == name {
			return &a
		}
	}
	for _, a := range apps {
		if strings.EqualFold(a.meta.Name, name) || strings.EqualFold(a.meta.ID, name) ||
			slugify(a.meta.Name) == slugify(name) {
			return &a
		}
	}
	return nil
}

func resolveApp(name string) installedApp {
	if a := findInstalled(name); a != nil {
		return *a
	}
	die("no installed app matching '%s' (see: brunton ls)", name)
	return installedApp{}
}

var versionRe = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?(?:[-._][A-Za-z0-9.]+)?)`)

func guessVersion(d *desktopFile, appimage string) string {
	if d != nil {
		if v := d.get("Desktop Entry", "X-AppImage-Version", ""); v != "" {
			return v
		}
	}
	base := filepath.Base(appimage)
	for _, suf := range []string{".tar.gz", ".tar.xz", ".tgz", ".zip", ".AppImage"} {
		if strings.HasSuffix(strings.ToLower(base), strings.ToLower(suf)) {
			base = base[:len(base)-len(suf)]
			break
		}
	}
	if m := versionRe.FindString(base); m != "" {
		return m
	}
	return ""
}

// cmdInstallTarget installs from a local path, a remote URL, or a catalog name.
// sha256, when known, is what the download must match.
func cmdInstallTarget(target string, force, yes bool, catalog, catalogID, hub, sha256 string) {
	switch {
	case isURL(target):
		workdir, err := os.MkdirTemp("", "brunton-dl-")
		if err != nil {
			die("%v", err)
		}
		defer os.RemoveAll(workdir)
		path := downloadFileChecked(target, workdir, sha256)
		cmdInstallDispatch(path, force, target, catalog, catalogID, "", "")
	case fileExists(target):
		cmdInstallDispatch(target, force, "", catalog, catalogID, "", "")
	case strings.ContainsAny(target, "/\\") || strings.HasSuffix(strings.ToLower(target), ".appimage"):
		die("no such file: %s", target)
	default:
		cmdInstallCatalog(target, force, yes, hub)
	}
	if jsonMode && installOutcome.action != "" {
		out := map[string]any{"action": installOutcome.action}
		if installOutcome.meta != nil {
			out["app"] = installOutcome.meta
		}
		jsonResult = out
	}
}

// cmdInstallDispatch routes a local file to the right installer by content.
func cmdInstallDispatch(path string, force bool, sourceURL, catalog, catalogID, versionHint, nameHint string) {
	kind := fileKind(path)
	// the name first: an .apk is a zip, an Arch package a tar.xz
	if f := foreignByName(path); f != nil && kind != "appimage" {
		refuse(f, filepath.Base(path), sourceURL != "")
	}
	if kind == "" {
		if f := foreignByContent(path); f != nil {
			refuse(f, filepath.Base(path), sourceURL != "")
		}
		die("%s is not a file type Brunton knows. It installs %s.", filepath.Base(path), supportedFormats)
	}
	if kind == "appimage" {
		cmdInstall(path, force, sourceURL, catalog, catalogID, versionHint)
		return
	}
	if isBuiltinHub(catalog) {
		if e := builtinIn(catalog, catalogID); e != nil && e.cli {
			cmdInstallCLI(path, force, sourceURL, catalog, catalogID, versionHint, e.bins)
			return
		} else if e != nil {
			nameHint = e.title
		}
	}
	cmdInstallBundle(path, force, sourceURL, catalog, catalogID, versionHint, nameHint)
}

// findInTree locates an executable by base name, shallowest match first.
func findInTree(root, name string) string {
	best := ""
	bestDepth := 1 << 30
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != name {
			return nil
		}
		depth := strings.Count(strings.TrimPrefix(p, root), string(os.PathSeparator))
		if depth < bestDepth {
			best, bestDepth = p, depth
		}
		return nil
	})
	return best
}

// cmdInstallCLI installs CLI/SDK archives (google catalog): files + bin
// symlinks, no desktop entry or icons.
func cmdInstallCLI(path string, force bool, sourceURL, catalog, catalogID, versionHint string, bins []string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		die("%v", err)
	}
	info("Installing %s …", filepath.Base(abs))
	digest := sha256Of(abs)

	workdir, err := os.MkdirTemp("", "brunton-cli-")
	if err != nil {
		die("%v", err)
	}
	defer os.RemoveAll(workdir)
	extractRoot := extractArchive(abs, workdir)

	name := catalogID
	if name == "" {
		name = analyzeTarApp(extractRoot, filepath.Base(abs)).name
	}
	if name == "" {
		die("could not determine a name for %s", filepath.Base(abs))
	}
	appID := slugify(name)
	ver := versionHint
	if ver == "" && sourceURL != "" {
		ver = versionFromURL(sourceURL)
	}
	if ver == "" {
		ver = guessVersion(nil, abs)
	}

	var existingMeta *metadata
	for _, app := range installedApps() {
		if app.meta.ID == appID || app.meta.SHA256 == digest {
			existingMeta = app.meta
			break
		}
	}
	if existingMeta != nil {
		appID = existingMeta.ID
		if name == "" || catalogID == "" {
			name = existingMeta.Name
		}
	}
	if existingMeta != nil && existingMeta.SHA256 == digest && !force {
		if sourceURL != "" && existingMeta.SourceURL != sourceURL {
			existingMeta.SourceURL = sourceURL
			data, _ := json.MarshalIndent(existingMeta, "", "  ")
			_ = os.WriteFile(filepath.Join(appsRoot(), existingMeta.ID, metaFile), append(data, '\n'), 0o644)
		}
		setInstallOutcome("current", existingMeta)
		info("%s %s is already installed (identical file). Nothing to do.", name, ver)
		return
	}

	appDir := filepath.Join(appsRoot(), appID)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		die("cannot create app dir: %v", err)
	}
	newApp := filepath.Join(appDir, "app.new")
	_ = os.RemoveAll(newApp)
	if err := moveTree(extractRoot, newApp); err != nil {
		die("cannot install app files: %v", err)
	}
	appTree := filepath.Join(appDir, "app")
	oldApp := appTree + ".old"
	_ = os.RemoveAll(oldApp)
	if dirExists(appTree) {
		if err := os.Rename(appTree, oldApp); err != nil {
			die("cannot replace previous install: %v", err)
		}
	}
	if err := os.Rename(newApp, appTree); err != nil {
		die("cannot install app files: %v", err)
	}
	_ = os.RemoveAll(oldApp)

	if err := os.MkdirAll(binDir(), 0o755); err != nil {
		die("cannot create bin dir: %v", err)
	}
	var linked []string
	for _, b := range bins {
		found := findInTree(appTree, b)
		if found == "" {
			info("  warning: executable '%s' not found in archive", b)
			continue
		}
		_ = os.Chmod(found, 0o755)
		link := filepath.Join(binDir(), b)
		if st, err := os.Lstat(link); err != nil {
			_ = os.Symlink(found, link)
			linked = append(linked, b)
		} else if st.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(link)
			_ = os.Symlink(found, link)
			linked = append(linked, b)
		} else {
			info("  warning: %s exists and is not a symlink; left untouched", link)
		}
	}

	installedAt := nowISO()
	if existingMeta != nil && existingMeta.InstalledAt != "" {
		installedAt = existingMeta.InstalledAt
	}
	if sourceURL == "" && existingMeta != nil {
		sourceURL = existingMeta.SourceURL
	}
	if catalog == "" && existingMeta != nil {
		catalog, catalogID = existingMeta.Catalog, existingMeta.CatalogID
	}
	sourcePath := abs
	if sourceURL != "" {
		sourcePath = ""
	}
	format := "tar"
	if fileKind(abs) == "zip" {
		format = "zip"
	}
	meta := metadata{
		ID:               appID,
		Name:             name,
		Version:          ver,
		Format:           format,
		Bins:             linked,
		AppImageFilename: filepath.Base(abs),
		SourcePath:       sourcePath,
		SourceURL:        sourceURL,
		Catalog:          catalog,
		CatalogID:        catalogID,
		SHA256:           digest,
		DesktopSource:    appID,
		InstalledAt:      installedAt,
		UpdatedAt:        nowISO(),
		BruntonVersion:   version,
	}
	data, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(appDir, metaFile), append(data, '\n'), 0o644); err != nil {
		die("cannot write metadata: %v", err)
	}
	refreshDatabases()

	action := "Installed"
	if existingMeta != nil {
		action = "Upgraded"
	}
	setInstallOutcome(strings.ToLower(action), &meta)
	info("%s %s %s (CLI/SDK)", action, name, ver)
	info("  app files  : %s", appDir)
	if len(linked) > 0 {
		info("  terminal   : %s", strings.Join(linked, ", "))
	}
	if sourceURL != "" {
		info("  updates    : brunton update %s", appID)
	}
}

func cmdInstall(appimage string, force bool, sourceURL, catalog, catalogID, versionHint string) {
	abs, err := filepath.Abs(appimage)
	if err != nil {
		die("%v", err)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	if !fileExists(abs) {
		die("no such file: %s", abs)
	}
	if appimageType(abs) == 0 {
		die("%s does not look like an AppImage (expected ELF with AppImage magic or ISO9660)", filepath.Base(abs))
	}

	info("Installing %s …", filepath.Base(abs))
	digest := sha256Of(abs)

	workdir, err := os.MkdirTemp("", "brunton-")
	if err != nil {
		die("%v", err)
	}
	defer os.RemoveAll(workdir)

	root := extractAppImage(abs, workdir)
	stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	desktopSrc := findDesktopFile(root, stem)
	var cp *desktopFile
	if desktopSrc != "" {
		cp = parseDesktop(desktopSrc)
	}

	name := ""
	if cp != nil {
		name = cp.get("Desktop Entry", "Name", "")
	}
	if name == "" {
		name = stem
	}
	appID := slugify(name)
	ver := guessVersion(cp, abs)
	if ver == "" {
		ver = versionHint
	}
	if ver == "" && sourceURL != "" {
		ver = versionFromURL(sourceURL) // e.g. a GitHub release tag
	}
	desktopStem := stem
	if desktopSrc != "" {
		desktopStem = strings.TrimSuffix(filepath.Base(desktopSrc), ".desktop")
	}

	// match an existing install: same id, same source desktop id, or same file
	var existingMeta *metadata
	for _, app := range installedApps() {
		if app.meta.ID == appID || app.meta.DesktopSource == desktopStem || app.meta.SHA256 == digest {
			existingMeta = app.meta
			break
		}
	}
	if existingMeta != nil {
		appID = existingMeta.ID // keep stable id
	}
	if existingMeta != nil && existingMeta.SHA256 == digest && !force {
		if sourceURL != "" && existingMeta.SourceURL != sourceURL {
			existingMeta.SourceURL = sourceURL
			data, _ := json.MarshalIndent(existingMeta, "", "  ")
			_ = os.WriteFile(filepath.Join(appsRoot(), existingMeta.ID, metaFile), append(data, '\n'), 0o644)
			info("  recorded source URL for future updates: %s", sourceURL)
		}
		setInstallOutcome("current", existingMeta)
		info("%s %s is already installed (identical file). Nothing to do.", name, ver)
		return
	}

	appDir := filepath.Join(appsRoot(), appID)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		die("cannot create app dir: %v", err)
	}
	target := filepath.Join(appDir, filepath.Base(abs))

	// place the AppImage atomically
	incoming := filepath.Join(appDir, ".incoming-"+filepath.Base(abs))
	if err := copyFile(abs, incoming, 0o755); err != nil {
		die("cannot copy AppImage: %v", err)
	}
	if err := os.Rename(incoming, target); err != nil {
		die("cannot install AppImage: %v", err)
	}
	if existingMeta != nil && existingMeta.AppImageFilename != "" &&
		existingMeta.AppImageFilename != filepath.Base(abs) {
		_ = os.Remove(filepath.Join(appDir, existingMeta.AppImageFilename))
	}
	if existingMeta != nil && (existingMeta.Format == "tar" || existingMeta.Format == "zip") {
		removeOtherFormat(appDir, existingMeta, "appimage", filepath.Base(abs))
	}

	// icons
	iconSrcName := ""
	if cp != nil {
		iconSrcName = cp.get("Desktop Entry", "Icon", "")
	}
	iconName, iconFiles := installIcons(root, iconSrcName, appID)
	if iconName == "" {
		info("  warning: no icon found inside the AppImage")
	}

	// desktop entry
	if cp == nil {
		cp = &desktopFile{}
		de := cp.addSection("Desktop Entry")
		de.set("Type", "Application")
		de.set("Name", name)
		de.set("Exec", "AppRun")
		de.set("Terminal", "false")
		info("  warning: no .desktop file inside; generated a minimal one")
	}
	desktopDest := filepath.Join(applicationsDir(), appID+".desktop")
	writeDesktopEntry(cp, desktopDest, target, appID, iconName, ver)
	validateDesktop(desktopDest)

	// terminal launcher
	if err := os.MkdirAll(binDir(), 0o755); err != nil {
		die("cannot create bin dir: %v", err)
	}
	link := filepath.Join(binDir(), appID)
	if st, err := os.Lstat(link); err != nil {
		if err := os.Symlink(target, link); err != nil {
			die("cannot create launcher symlink: %v", err)
		}
	} else if st.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(link)
		if err := os.Symlink(target, link); err != nil {
			die("cannot create launcher symlink: %v", err)
		}
	} else {
		info("  warning: %s exists and is not a symlink; left untouched", link)
	}

	// update capability
	upd := detectUpdate(root, abs)

	// metadata
	installedAt := nowISO()
	if existingMeta != nil && existingMeta.InstalledAt != "" {
		installedAt = existingMeta.InstalledAt
	}
	fromURL := sourceURL != ""
	if sourceURL == "" && existingMeta != nil {
		sourceURL = existingMeta.SourceURL // preserve recorded origin on local upgrades
	}
	if catalog == "" && existingMeta != nil {
		catalog, catalogID = existingMeta.Catalog, existingMeta.CatalogID
	}
	sourcePath := abs
	if fromURL {
		sourcePath = "" // downloaded temp file is ephemeral; the URL is the source
	}
	meta := metadata{
		ID:               appID,
		Name:             name,
		Version:          ver,
		AppImageFilename: filepath.Base(abs),
		SourcePath:       sourcePath,
		SourceURL:        sourceURL,
		Catalog:          catalog,
		CatalogID:        catalogID,
		SHA256:           digest,
		DesktopSource:    desktopStem,
		UpdateInfo:       embeddedUpdateInfo(abs),
		Update:           &upd,
		Icons:            iconFiles,
		InstalledAt:      installedAt,
		UpdatedAt:        nowISO(),
		BruntonVersion:   version,
	}
	data, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(appDir, metaFile), append(data, '\n'), 0o644); err != nil {
		die("cannot write metadata: %v", err)
	}

	// clean icons from a previous install that are no longer used
	if existingMeta != nil {
		current := map[string]bool{}
		for _, rel := range iconFiles {
			current[rel] = true
		}
		for _, rel := range existingMeta.Icons {
			if !current[rel] {
				_ = os.Remove(filepath.Join(iconsDir(), rel))
			}
		}
	}

	refreshDatabases()

	action := "Installed"
	if existingMeta != nil {
		action = "Upgraded"
	}
	setInstallOutcome(strings.ToLower(action), &meta)
	if ver != "" {
		info("%s %s %s", action, name, ver)
	} else {
		info("%s %s", action, name)
	}
	info("  menu entry : %s", desktopDest)
	info("  app files  : %s", appDir)
	inPath := false
	for _, p := range strings.Split(os.Getenv("PATH"), ":") {
		if p == binDir() {
			inPath = true
			break
		}
	}
	if inPath {
		info("  terminal   : %s", appID)
	} else {
		info("  terminal   : %s  (note: %s is not in your PATH)", appID, binDir())
	}
	info("  updates    : %s", upd.summary())
}

// ---------------------------------------------------------------------------
// list / info / uninstall / update
// ---------------------------------------------------------------------------

func cmdList() {
	apps := installedApps()
	if jsonMode {
		metas := []*metadata{}
		for _, a := range apps {
			metas = append(metas, a.meta)
		}
		jsonResult = metas
		return
	}
	if len(apps) == 0 {
		info("No AppImages installed via brunton.")
		return
	}
	idWidth, verWidth := 20, 12
	for _, a := range apps {
		idWidth, verWidth = max(idWidth, len(a.meta.ID)), max(verWidth, len(a.meta.Version))
	}
	row := fmt.Sprintf("%%-%ds %%-24s %%-%ds %%s", idWidth, verWidth)
	info("%s", paint("1", fmt.Sprintf(row, "ID", "NAME", "VERSION", "UPDATE")))
	for _, a := range apps {
		ver := a.meta.Version
		if ver == "" {
			ver = "?"
		}
		name := a.meta.Name
		if len(name) > 24 {
			name = name[:23] + "…"
		}
		// UPDATE is the last column, so ANSI codes cannot break alignment
		info(row, a.meta.ID, name, ver, paintMethod(a.meta.updateMethod()))
	}
	info("\n%s", updateLegend(true))
}

func cmdInfo(name string, hub string) {
	prefixHub, base, ok := splitHubName(name)
	if !ok {
		die("unknown hub in '%s' (valid hubs: %s)", name, hubList)
	}
	if hub != "" && prefixHub != "" && hub != prefixHub {
		die("conflicting hubs: '%s' prefix vs --source=%s", name, hub)
	}
	if hub == "" {
		hub = prefixHub
	}
	// an explicit hub asks about that hub: skip an install known to be from another
	if a := findInstalled(base); a != nil && (hub == "" || a.meta.Catalog == "" || a.meta.Catalog == hub) {
		if jsonMode {
			jsonResult = map[string]any{"installed": true, "name": a.meta.Name, "app": a.meta, "details": detailsOf(*a)}
		} else {
			printInstalledInfo(*a)
		}
		return
	}
	// not installed: look it up in the catalogs
	a, ok := findCatalogAppIn(loadCatalogs(false), base, hub)
	if !ok {
		if hub != "" {
			die("no installed app or %s catalog entry matching '%s' (see: brunton ls, brunton search)", hub, base)
		}
		die("no installed app or catalog entry matching '%s' (see: brunton ls, brunton search)", base)
	}
	rel, err := resolveCatalogApp(a)
	if jsonMode {
		out := map[string]any{
			"installed": false, "name": a.Name, "catalog": a.Catalog,
			"description": a.Description, "author": a.Author, "license": a.License,
			"categories": a.Categories, "cli": a.CLI,
		}
		if a.GitHub != "" {
			out["github"] = a.GitHub
		}
		if a.DownloadPage != "" {
			out["downloadPage"] = a.DownloadPage
		}
		if rel != nil {
			out["release"] = rel
			if len(rel.Assets) > 0 {
				out["installUrl"] = pickAsset(rel.Assets, a.Name).URL // what "add" will fetch
			}
		}
		if err != nil {
			out["resolveError"] = err.Error()
		}
		jsonResult = out
		return
	}
	printCatalogApp(a, rel, err)
	if rel != nil && len(rel.Assets) > 0 {
		info("\nInstall with: brunton add %s", a.Name)
	}
}

// appDetails is what is derived from disk rather than recorded: where an
// installed app's files are, and what its menu entry declares.
type appDetails struct {
	App        string   `json:"app"`              // the AppImage, or the folder of an extracted bundle
	Size       int64    `json:"size,omitempty"`   // AppImage only
	Missing    bool     `json:"missing"`          // App no longer exists
	Binary     string   `json:"binary,omitempty"` // bundles: the program the launcher starts
	MenuEntry  string   `json:"menuEntry,omitempty"`
	Launchers  []string `json:"launchers"`
	Icons      []string `json:"icons"`
	SourceFile string   `json:"sourceFile,omitempty"` // local file it was installed from, if still there
	MimeTypes  string   `json:"mimeTypes,omitempty"`
	Comment    string   `json:"comment,omitempty"`
}

func detailsOf(a installedApp) appDetails {
	m := a.meta
	d := appDetails{Launchers: []string{}, Icons: []string{}}
	if len(m.Bins) > 0 || m.Format == "tar" || m.Format == "zip" {
		d.App = filepath.Join(a.dir, "app")
		if m.Binary != "" {
			d.Binary = filepath.Join(a.dir, m.Binary)
		}
	} else {
		d.App = filepath.Join(a.dir, m.AppImageFilename)
	}
	if st, err := os.Stat(d.App); err != nil {
		d.Missing = true
	} else if !st.IsDir() {
		d.Size = st.Size()
	}
	for _, b := range m.Bins {
		d.Launchers = append(d.Launchers, filepath.Join(binDir(), b))
	}
	if len(m.Bins) == 0 {
		d.Launchers = append(d.Launchers, filepath.Join(binDir(), m.ID))
		d.MenuEntry = filepath.Join(applicationsDir(), m.ID+".desktop")
		if e := parseDesktop(d.MenuEntry); e != nil {
			d.MimeTypes = strings.TrimSuffix(e.get("Desktop Entry", "MimeType", ""), ";")
			d.Comment = e.get("Desktop Entry", "Comment", "")
		}
	}
	icons := append([]string{}, m.Icons...)
	size := func(rel string) int {
		if strings.HasPrefix(rel, "scalable/") {
			return 1 << 20
		}
		n, _ := strconv.Atoi(strings.SplitN(rel, "x", 2)[0])
		return n
	}
	sort.SliceStable(icons, func(i, j int) bool { return size(icons[i]) > size(icons[j]) })
	for _, rel := range icons {
		d.Icons = append(d.Icons, filepath.Join(iconsDir(), rel))
	}
	if m.SourcePath != "" && fileExists(m.SourcePath) {
		d.SourceFile = m.SourcePath
	}
	return d
}

func printInstalledInfo(a installedApp) {
	d := detailsOf(a)
	m := a.meta
	info("%s (%s)", m.Name, m.ID)
	if m.Version != "" {
		info("  version    : %s", m.Version)
	}
	info("  installed  : %s", m.InstalledAt)
	info("  updated    : %s", m.UpdatedAt)
	switch {
	case len(m.Bins) > 0:
		info("  format     : CLI/SDK (%s archive)", m.Format)
		info("  app files  : %s", d.App)
		info("  terminal   : %s", strings.Join(m.Bins, ", "))
	case m.Format == "tar" || m.Format == "zip":
		info("  format     : %s bundle", m.Format)
		info("  app files  : %s", d.App)
		info("  binary     : %s", d.Binary)
	default:
		if d.Missing {
			info("  appimage   : %s (MISSING)", d.App)
		} else {
			info("  appimage   : %s (%s)", d.App, humanSize(d.Size))
		}
	}
	if len(m.Bins) == 0 {
		info("  menu entry : %s", d.MenuEntry)
		info("  launcher   : %s", d.Launchers[0])
	}
	if m.SourceURL != "" {
		info("  source url : %s", m.SourceURL)
	}
	if m.Catalog != "" {
		info("  catalog    : %s (%s)", m.Catalog, m.CatalogID)
	}
	if d.SourceFile != "" {
		info("  source file: %s", d.SourceFile)
	}
	if len(m.SHA256) >= 16 {
		info("  sha256     : %s…", m.SHA256[:16])
	}
	if m.Update != nil {
		info("  updates    : %s", m.Update.summary())
		if m.Update.FeedURL != "" {
			info("               feed: %s", m.Update.FeedURL)
		}
		if m.Update.Channel != "" {
			info("               channel: %s", m.Update.Channel)
		}
	} else {
		info("  updates    : %s (re-install with brunton to detect)", m.updateMethod())
	}
	if m.UpdateInfo != "" {
		info("  upd_info   : %s", m.UpdateInfo)
	}
	if len(m.Icons) > 0 {
		info("  icons      : %d sizes in %s", len(m.Icons), iconsDir())
	}
	if d.MimeTypes != "" {
		info("  mime types : %s", d.MimeTypes)
	}
	if d.Comment != "" {
		info("  comment    : %s", d.Comment)
	}
}

func cmdUninstall(name string) {
	a := resolveApp(name)
	m := a.meta
	_ = os.Remove(filepath.Join(applicationsDir(), m.ID+".desktop"))
	for _, rel := range m.Icons {
		_ = os.Remove(filepath.Join(iconsDir(), rel))
	}
	link := filepath.Join(binDir(), m.ID)
	if st, err := os.Lstat(link); err == nil && st.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(link)
	}
	for _, b := range m.Bins {
		bl := filepath.Join(binDir(), b)
		if st, err := os.Lstat(bl); err == nil && st.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(bl); err == nil && strings.HasPrefix(target, a.dir) {
				_ = os.Remove(bl)
			}
		}
	}
	if err := os.RemoveAll(a.dir); err != nil {
		die("cannot remove app dir: %v", err)
	}
	refreshDatabases()
	info("Uninstalled %s. User settings (e.g. ~/.config) were left untouched.", m.Name)
	if jsonMode {
		jsonResult = map[string]string{"removed": m.ID, "name": m.Name}
	}
}

var githubAssetRe = regexp.MustCompile(`github\.com/([^/]+/[^/]+)/releases/download/([^/]+)/`)

func fetchURLBytes(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "brunton/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// parseUpdaterManifest reads an electron-updater generic-provider
// latest-linux.yml and returns the (absolute) artifact URL.
func parseUpdaterManifest(data []byte, feedBase string) string {
	var path, firstURL string
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "path:") {
			path = strings.TrimSpace(strings.TrimPrefix(t, "path:"))
		}
		if strings.HasPrefix(t, "url:") || strings.HasPrefix(t, "- url:") {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(t, "- "), "url:"))
			if firstURL == "" {
				firstURL = v
			}
		}
	}
	u := firstURL
	if u == "" {
		u = path
	}
	if u == "" {
		return ""
	}
	if isURL(u) {
		return u
	}
	return feedBase + u
}

// resolveVendorLatest handles vendors that publish current download URLs on
// a download page (pattern from the user's antigravity-user-installer script).
// Google Antigravity family: app on storage.googleapis.com/antigravity-public,
// IDE on edgedl.me.gvt1.com — both listed at antigravity.google/download.
func resolveVendorLatest(m *metadata) (string, string, error) {
	u := m.SourceURL
	if !strings.Contains(strings.ToLower(u), "antigravity") || !strings.HasSuffix(strings.ToLower(u), ".tar.gz") {
		return "", "", nil
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return "", "", nil
	}
	base := filepath.Base(u)
	if unesc, err := url.PathUnescape(base); err == nil {
		base = unesc
	}
	resolved, err := antigravityURL(base)
	if err != nil {
		return "", "", err
	}
	return resolved, "antigravity.google download page", nil
}

// resolveLatestSource tries to discover a newer download source than the
// recorded (possibly version-pinned) one. It returns "" with no error when
// nothing better can exist; the caller then re-fetches the recorded URL. When
// a check that should have worked failed, it returns the error instead:
// re-fetching a pinned URL would wrongly report "already current".
// latestSource is where the newest version of an app can be downloaded, and
// its SHA-256 when the publisher states it.
type latestSource struct {
	url, how, sha256 string
}

func resolveLatestSource(m *metadata) (latestSource, error) {
	var failed error
	fail := func(err error) {
		if failed == nil {
			failed = err
		}
	}
	// 0. vendor download pages (Google Antigravity family)
	if u, how, err := resolveVendorLatest(m); u != "" {
		return latestSource{url: u, how: how}, nil
	} else if err != nil {
		fail(err)
	}
	// VS Code-based apps: their own update service names the download
	if m.Update != nil && m.Update.Provider == "vscode" && m.Update.FeedURL != "" {
		if src, err := vscodeLatest(m.Update.FeedURL); err != nil {
			fail(err)
		} else {
			return src, nil
		}
	}
	// 1. GitHub release asset URL → newest release, same asset preferred
	if mm := githubAssetRe.FindStringSubmatch(m.SourceURL); mm != nil {
		// the same kind of file as installed: a tar.gz install stays a tar.gz
		rel, err := resolveGitHubReleaseOf(mm[1], installedKind(m.SourceURL))
		tag, _ := url.PathUnescape(mm[2])
		switch {
		case err != nil:
			fail(err)
		case len(rel.Assets) > 0:
			want := filepath.Base(m.SourceURL)
			for _, as := range rel.Assets {
				if as.Name == want || versionless(as.Name) == versionless(want) {
					return latestSource{as.URL, "GitHub latest release", as.SHA256}, nil
				}
			}
			best := pickAsset(rel.Assets, m.Name)
			return latestSource{best.URL, "GitHub latest release", best.SHA256}, nil
		case rel.Version != tag:
			fail(fmt.Errorf("the latest release of %s (%s) has no %s AppImage; check https://github.com/%s/releases and run: brunton add <url>",
				mm[1], rel.Version, archSuffix(), mm[1]))
		default:
			return latestSource{}, nil // pinned to the latest release already
		}
	}
	// 2. catalog provenance → re-resolve the entry on the same hub
	if m.Catalog != "" && m.CatalogID != "" {
		if a, ok := findCatalogAppIn(loadCatalogs(false), m.CatalogID, m.Catalog); !ok {
			fail(fmt.Errorf("no entry '%s' in the %s catalog", m.CatalogID, m.Catalog))
		} else if rel, err := resolveCatalogApp(a); err != nil {
			fail(err)
		} else if len(rel.Assets) == 0 {
			fail(fmt.Errorf("no %s AppImage in release %s", archSuffix(), rel.Version))
		} else {
			best := pickAsset(rel.Assets, a.Name)
			return latestSource{best.URL, m.Catalog + " catalog", best.SHA256}, nil
		}
	}
	// 3. electron-updater generic feed → standard latest-linux.yml manifest.
	// Many vendors use private protocols here, so a miss is not a failure.
	if m.Update != nil && m.Update.Provider == "generic" && m.Update.FeedURL != "" {
		feed := m.Update.FeedURL
		if !strings.HasSuffix(feed, "/") {
			feed += "/"
		}
		if data, err := fetchURLBytes(feed + "latest-linux.yml"); err == nil {
			if u := parseUpdaterManifest(data, feed); u != "" {
				return latestSource{url: u, how: "updater manifest"}, nil
			}
		}
	}
	return latestSource{}, failed
}

func vscodeMetadata(address string) (latestSource, error) {
	data, err := fetchURLBytes(address)
	if err != nil {
		return latestSource{}, err
	}
	var v struct {
		Current  string `json:"currentRelease"`
		Releases []struct {
			Version  string `json:"version"`
			UpdateTo struct {
				URL string `json:"url"`
			} `json:"updateTo"`
		} `json:"releases"`
	}
	if json.Unmarshal(data, &v) != nil {
		return latestSource{}, fmt.Errorf("malformed update metadata")
	}
	for _, r := range v.Releases {
		if (v.Current == "" || r.Version == v.Current) && strings.HasPrefix(r.UpdateTo.URL, "https://") && hasAppExt(r.UpdateTo.URL) {
			return latestSource{url: r.UpdateTo.URL, how: "the app's update service"}, nil
		}
	}
	return latestSource{}, fmt.Errorf("the update metadata names no Linux download")
}

// installedKind is the file suffix of an installed download.
func installedKind(source string) string {
	name := strings.ToLower(filepath.Base(source))
	for _, suffix := range []string{".tar.gz", ".tgz", ".tar.xz", ".zip"} {
		if strings.HasSuffix(name, suffix) {
			return suffix
		}
	}
	return ".appimage"
}

// versionless lets "App-1.2.3-linux-x64.tar.gz" match "App-1.3.0-linux-x64.tar.gz".
func versionless(name string) string {
	return regexp.MustCompile(`\d+(\.\d+)+`).ReplaceAllString(strings.ToLower(name), "#")
}

// removeOtherFormat deletes what an install in the other format left: the
// extracted folder of an archive, or the file of an AppImage.
func removeOtherFormat(appDir string, old *metadata, nowKind, nowFile string) {
	if old == nil {
		return
	}
	if nowKind == "appimage" {
		_ = os.RemoveAll(filepath.Join(appDir, "app"))
		_ = os.Remove(filepath.Join(appDir, "brunton-launch.sh"))
	} else if old.AppImageFilename != "" && old.Format == "" {
		_ = os.Remove(filepath.Join(appDir, old.AppImageFilename))
	}
}

func vscodeLatest(feed string) (latestSource, error) {
	data, err := fetchURLBytes(feed)
	if err != nil {
		// Kiro and others publish <updateUrl>/<quality>/metadata-linux-<arch>-<quality>.json
		if m := regexp.MustCompile(`^(.+)/api/update/(linux-[a-z0-9]+)/([a-z]+)/latest$`).FindStringSubmatch(feed); m != nil {
			if src, merr := vscodeMetadata(fmt.Sprintf("%s/%s/metadata-%s-%s.json", m[1], m[3], m[2], m[3])); merr == nil {
				return src, nil
			}
		}
		return latestSource{}, fmt.Errorf("the app's update service did not answer: %v", err)
	}
	var v struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256hash"`
	}
	if json.Unmarshal(data, &v) != nil || !strings.HasPrefix(v.URL, "https://") {
		return latestSource{}, fmt.Errorf("the app's update service gave no download")
	}
	return latestSource{v.URL, "the app's update service", strings.ToLower(v.SHA256)}, nil
}

func cmdUpdate(name string) {
	a := resolveApp(name)
	status := updateOne(a)
	if jsonMode {
		jsonResult = map[string]string{"id": a.meta.ID, "name": a.meta.Name, "status": status}
	}
}

func installStatus(appDir, oldSHA string) string {
	if m := loadMeta(appDir); m != nil && m.SHA256 != oldSHA {
		return "updated"
	}
	return "current"
}

// updateOne updates a single app; returns a status for batch summaries.
func updateOne(a installedApp) string {
	m := a.meta
	oldSHA := m.SHA256
	src, err := resolveLatestSource(m)
	if err != nil {
		die("cannot check %s for updates: %v", m.Name, err)
	}
	// the publisher's checksum says whether anything changed: skip the download
	if src.sha256 != "" && strings.EqualFold(src.sha256, m.SHA256) {
		info("%s is up to date (checked via %s).", strings.TrimSpace(m.Name+" "+m.Version), src.how)
		return "current"
	}
	if src.url != "" {
		info("Updating %s via %s", m.Name, src.how)
		cmdInstallTarget(src.url, false, true, m.Catalog, m.CatalogID, "", src.sha256)
		return installStatus(a.dir, oldSHA)
	}
	if m.SourceURL != "" {
		info("Updating %s from %s", m.Name, m.SourceURL)
		cmdInstallTarget(m.SourceURL, false, true, m.Catalog, m.CatalogID, "", "")
		return installStatus(a.dir, oldSHA)
	}
	if m.Update != nil && m.Update.Method == "self" {
		if m.Format == "tar" || m.Format == "zip" {
			info("%s ships an updater (%s), but built-in Linux updaters", m.Name, m.Update.summary())
			info("typically target AppImage installs, not extracted bundles.")
			info("Update by re-adding a newer build: brunton add <newer file or URL>")
			return "needs-source"
		}
		info("%s updates itself (%s). Nothing to do.", m.Name, m.Update.summary())
		return "self"
	}
	if m.Update != nil && m.Update.Method == "zsync" {
		info("%s supports delta updates via AppImageUpdate:", m.Name)
		info("  %s", m.Update.FeedURL)
		return "zsync"
	}
	die("%s has no recorded download URL and no built-in updater.\n"+
		"Download the newer build manually, then run: brunton add <file>", m.Name)
	return "manual"
}

// updateOneSafe isolates per-app failures so a batch can continue.
func updateOneSafe(a installedApp) (status, errMsg string) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(fatal); ok {
				fmt.Fprintf(os.Stderr, "error: %s\n", f.msg)
				status, errMsg = "error", f.msg
				return
			}
			panic(r)
		}
	}()
	return updateOne(a), ""
}

func cmdUpdateAll() {
	apps := installedApps()
	if len(apps) == 0 {
		info("Nothing installed via brunton.")
		return
	}
	counts := map[string]int{}
	results := []map[string]string{}
	for _, a := range apps {
		info("── %s (%s)", a.meta.Name, a.meta.ID)
		status, errMsg := updateOneSafe(a)
		counts[status]++
		r := map[string]string{"id": a.meta.ID, "name": a.meta.Name, "status": status}
		if errMsg != "" {
			r["error"] = errMsg
		}
		results = append(results, r)
	}
	if jsonMode {
		jsonResult = results
		return
	}
	labels := [][2]string{
		{"updated", "updated"},
		{"current", "already current"},
		{"self", "self-updating"},
		{"zsync", "zsync (AppImageUpdate)"},
		{"needs-source", "need a newer build"},
		{"manual", "need a newer build"},
		{"error", "errors"},
	}
	var parts []string
	for _, l := range labels {
		if counts[l[0]] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[l[0]], l[1]))
		}
	}
	info("")
	info("Summary: %s", strings.Join(parts, " · "))
}

func cmdRefresh() {
	info("Refreshing catalog caches …")
	off := loadOfficialCatalog(true)
	am := loadAMCatalog(true)
	info("  official : %d apps (appimage.github.io feed.json)", len(off))
	info("  am       : %d AppImages (ivan-hc/AM)", len(am))
	builtin := map[string]int{}
	for _, a := range loadBuiltinCatalogs() {
		builtin[a.Catalog]++
	}
	for _, h := range []string{"google", "jetbrains", "brunton"} {
		info("  %-9s: %d entries (built-in, always current)", h, builtin[h])
	}
	info("Cache location: %s", cacheDir())
	if jsonMode {
		jsonResult = map[string]int{"official": len(off), "am": len(am), "google": builtin["google"], "jetbrains": builtin["jetbrains"], "brunton": builtin["brunton"]}
	}
}

func cmdSelfUninstall(yes bool) {
	exe, err := os.Executable()
	if err != nil {
		die("cannot locate the running executable: %v", err)
	}
	realExe, _ := filepath.EvalSymlinks(exe)
	link := filepath.Join(binDir(), "brunton")
	cache := cacheDir()
	apps := installedApps()

	info("This will remove Brunton itself:")
	info("  launcher : %s", link)
	info("  caches   : %s", cache)
	if realExe == link {
		info("  binary   : %s (the running executable)", realExe)
	}
	info("Your %d installed app(s) and their menu entries/launchers are KEPT.", len(apps))
	if !yes {
		if jsonMode || !stdinIsTTY() {
			die("refusing non-interactive self-uninstall; re-run with --yes")
		}
		fmt.Print("Proceed? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
		default:
			info("Aborted.")
			return
		}
	}
	if st, err := os.Lstat(link); err == nil {
		if st.Mode()&os.ModeSymlink != 0 || realExe == link {
			_ = os.Remove(link)
			info("Removed %s", link)
		} else {
			info("  warning: %s is not a symlink to this binary; left untouched", link)
		}
	}
	_ = os.RemoveAll(cache)
	info("Removed %s", cache)
	if realExe != link {
		info("Binary left in place: %s", realExe)
		info("Delete it manually if you want the executable gone too.")
		info("To remove installed apps as well: %s rm <app>", realExe)
	} else if len(apps) > 0 {
		info("To remove installed apps as well, delete ~/.local/share/brunton/<id>")
		info("plus their entries in ~/.local/share/applications and ~/.local/bin.")
	}
	info("Brunton uninstalled. Your installed apps keep working.")
	if jsonMode {
		jsonResult = map[string]any{"uninstalled": true, "keptApps": len(apps)}
	}
}

// ---------------------------------------------------------------------------
// main
// ---------------------------------------------------------------------------

func usage() {
	rows := [][3]string{
		{"brunton <file.AppImage>", "install a local file (shortcut for add)", ""},
		{"brunton add <file|URL|[hub:]name>", "install from a file, URL, or catalog name", "install"},
		{"brunton search <query>", "search the app catalogs (" + hubList + ")", ""},
		{"brunton ls", "list installed apps and how they update", "list"},
		{"brunton info <app>", "details: installed app, or catalog entry + source", "show"},
		{"brunton rm <app>", "uninstall an app (keeps user settings)", "remove, del, delete, uninstall"},
		{"brunton update <app>", "update from the recorded or re-resolved source", "upgrade"},
		{"brunton update --all", "update every installed app", ""},
		{"brunton refresh", "force-refresh the catalog caches", "sync"},
		{"brunton ui", "interactive terminal UI (browse, install, update)", ""},
		{"brunton gui", "web GUI/PWA at 127.0.0.1:9999 (installable standalone)", ""},
		{"brunton service <action>", "run the GUI in the background: install, restart, status, uninstall", ""},
		{"brunton self-update", "update Brunton itself (--check: only look)", ""},
		{"brunton self-uninstall", "remove Brunton itself (keeps installed apps)", ""},
		{"brunton --version", "print version", ""},
		{"brunton --help", "show this help", ""},
	}
	width := 0
	for _, r := range rows {
		if len(r[0]) > width {
			width = len(r[0])
		}
	}
	// uniform description column for commands and options alike
	pad := func(cmd string) string {
		return "  " + paint("36", cmd) + strings.Repeat(" ", width-len(cmd)+2)
	}
	var b strings.Builder
	// as in the real logo: a heavy word on a red bar of the same width
	logoWidth := 0
	for _, line := range strings.Split(logo, "\n") {
		logoWidth = max(logoWidth, len(line))
	}
	b.WriteString("\n" + paint("1", logo) + "\n" + paint("38;5;160", strings.Repeat("▀", logoWidth)) + "\n\n")
	b.WriteString(paint("1", "brunton") + " " + paint("2", "v"+version) +
		" — install AppImages & app bundles as proper desktop applications\n\n")
	b.WriteString(paint("1", "Usage:") + "\n")
	for _, r := range rows {
		b.WriteString(pad(r[0]) + r[1] + "\n")
		if r[2] != "" {
			// aliases sit 4 columns right of the command's own indent
			b.WriteString("      " + paint("2", "aliases: "+r[2]) + "\n")
		}
	}
	b.WriteString("\n" + paint("1", "Options:") + "\n")
	b.WriteString(pad("--force") + "reinstall even if the identical file is installed\n")
	b.WriteString(pad("--yes") + "skip the confirmation when installing by catalog name\n")
	b.WriteString(pad("--refresh") + "force-refresh the cached catalogs (search)\n")
	b.WriteString(pad("--source") + "pick a hub: " + hubList + " (add/info/search)\n")
	b.WriteString(pad("--json") + "machine-readable output (used by the ui/gui front-ends)\n")
	b.WriteString(pad("--port") + "GUI port (default 9999; 0 = random)\n")
	b.WriteString(pad("--no-open") + "GUI: do not launch a browser\n")
	b.WriteString("\n<app> matches an installed app by id or name (see " + paint("36", "brunton ls") + ").\n")
	b.WriteString("Catalog names can be hub-qualified: jetbrains:pycharm, google:flutter, am:android-studio, …\n")
	b.WriteString("Re-running add with a newer build of the same app upgrades it in place.\n")
	b.WriteString("Catalogs: appimage.github.io (official), google, jetbrains and brunton (built in), AM (community).\n")
	b.WriteString("Installing by name shows the app's details and source, then asks to confirm.\n")
	b.WriteString(updateLegend(false) + "\n")
	b.WriteString("\n" + paint("2", fmt.Sprintf("brunton %s · released %s · ", version, releaseDate)) +
		paint("36", projectURL) + "\n\n")
	fmt.Print(b.String())
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(fatal); ok {
				if jsonMode {
					out := map[string]any{"error": f.msg}
					if f.foreign != nil {
						out["unsupported"] = f.foreign
					}
					emitJSON(out)
				} else {
					fmt.Fprintf(os.Stderr, "error: %s\n", f.msg)
				}
				os.Exit(1)
			}
			panic(r)
		}
	}()
	var force, yes, refresh, all, noOpen, check, noRestart bool
	var source string
	var port int = 9999
	var rest []string
	args := os.Args[1:]
	for _, a := range args {
		if a == "--json" {
			jsonMode = true // pre-scan: flags like --version act immediately
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--force":
			force = true
		case a == "--yes" || a == "-y":
			yes = true
		case a == "--refresh":
			refresh = true
		case a == "--all":
			all = true
		case a == "--json":
			jsonMode = true
		case a == "--source":
			if i+1 >= len(args) {
				die("--source requires a hub (%s)", hubList)
			}
			i++
			source = strings.ToLower(args[i])
		case strings.HasPrefix(a, "--source="):
			source = strings.ToLower(strings.TrimPrefix(a, "--source="))
		case a == "--port":
			if i+1 >= len(args) {
				die("--port requires a number")
			}
			i++
			if n, err := strconv.Atoi(args[i]); err != nil || n < 0 || n > 65535 {
				die("invalid port: %s", args[i])
			} else {
				port = n
			}
		case strings.HasPrefix(a, "--port="):
			if n, err := strconv.Atoi(strings.TrimPrefix(a, "--port=")); err != nil || n < 0 || n > 65535 {
				die("invalid port: %s", a)
			} else {
				port = n
			}
		case a == "--check":
			check = true
		case a == "--no-restart": // used by the web GUI, which restarts itself
			noRestart = true
		case a == "--no-open":
			noOpen = true
		case a == "--version":
			if jsonMode {
				emitJSON(map[string]string{"version": version, "released": releaseDate, "url": projectURL})
			} else {
				info("brunton %s", version)
			}
			return
		case a == "--help" || a == "-h":
			usage()
			return
		case a == "--list": // legacy alias
			cmdList()
			return
		case a == "--uninstall": // legacy alias
			if i+1 >= len(args) {
				die("--uninstall requires an app id")
			}
			cmdUninstall(args[i+1])
			return
		case strings.HasPrefix(a, "-"):
			die("unknown option: %s (see --help)", a)
		default:
			rest = append(rest, a)
		}
	}
	migrateLegacyRoot()
	if source != "" && !isValidHub(source) {
		die("unknown hub '%s' (valid hubs: %s)", source, hubList)
	}
	if len(rest) == 0 {
		if jsonMode {
			emitJSON(map[string]string{"error": "no command given"})
			os.Exit(2)
		}
		usage()
		os.Exit(2)
	}
	cmd, target := rest[0], ""
	if len(rest) > 1 {
		target = rest[1]
	}
	if all && cmd != "update" && cmd != "upgrade" {
		die("--all only applies to update")
	}
	needTarget := func() {
		if target == "" {
			die("'%s' requires an argument (see --help)", cmd)
		}
	}
	switch cmd {
	case "add", "install":
		needTarget()
		cmdInstallTarget(target, force, yes, "", "", source, "")
	case "search":
		needTarget()
		cmdSearch(target, refresh, source)
	case "ls", "list":
		cmdList()
	case "info", "show":
		needTarget()
		cmdInfo(target, source)
	case "rm", "remove", "del", "delete", "uninstall":
		needTarget()
		cmdUninstall(target)
	case "update", "upgrade":
		if all {
			if target != "" {
				die("update --all takes no app argument")
			}
			cmdUpdateAll()
		} else {
			needTarget()
			cmdUpdate(target)
		}
	case "refresh", "sync":
		cmdRefresh()
	case "ui":
		cmdTUI()
	case "gui":
		cmdGUI(port, noOpen)
	case "service":
		needTarget()
		cmdService(target, port)
	case "self-update":
		cmdSelfUpdate(check, !noRestart)
	case "self-uninstall":
		cmdSelfUninstall(yes)
	case "help":
		usage()
	default:
		// bare argument: local file, URL, or catalog name to install
		cmdInstallTarget(cmd, force, yes, "", "", source, "")
	}
	if jsonMode && jsonResult != nil {
		emitJSON(jsonResult)
	}
}
