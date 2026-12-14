#!/usr/bin/env python3
"""Builds docs/index.html and docs/llms.txt from tests/site/index.template.html.

README.md is the blueprint: commands, tables and lists come straight from it,
and the changelog from CHANGELOG.md.

    tests/build-site.py            write the files
    tests/build-site.py --check    fail if they are out of date (make test)
"""
import hashlib, html, json, re, sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
readme, changelog = (ROOT / "README.md").read_text(), (ROOT / "CHANGELOG.md").read_text()
main = (ROOT / "main.go").read_text()
version = re.search(r'^const version = "(.+)"', main, re.M)[1]
released = re.search(r'^const releaseDate = "(.+)"', main, re.M)[1]
DESCRIPTION = ("Brunton installs AppImages and tar.gz, tar.xz and zip app bundles as proper Linux desktop apps, with a menu entry, "
               "icon and updates. Command line, terminal UI and web UI. No root, no dependencies, free and open source.")


def section(title):
    """The README text under the heading that starts with title."""
    m = re.search(r"^(#+) " + re.escape(title) + r".*$", readme, re.M)
    if not m:
        sys.exit(f"README.md has no heading {title!r}")
    rest = readme[m.end():]
    end = re.search(r"^(#{1,%d} |---$)" % len(m[1]), re.sub(r"```.*?```", lambda c: " " * len(c[0]), rest, flags=re.S), re.M)
    return rest[:end.start()] if end else rest


def inline(text):
    text = html.escape(text, quote=False)
    text = re.sub(r"`([^`]+)`", r"<code>\1</code>", text)
    text = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", text)

    def link(m):
        url = m[2]
        if url.startswith("#"):
            url = {"#supported-linux-distributions--package-repositories": "#install", "#quick-install-linux": "#top"}.get(url, url)
        elif not url.startswith("http"):
            url = "https://github.com/fevangelou/brunton/blob/main/" + url
        return f'<a href="{url}">{m[1]}</a>'
    return re.sub(r"\[([^]]+)\]\(([^)]+)\)", link, text)


def block(title):
    code = re.search(r"```bash\n(.*?)```", section(title), re.S)
    if not code:
        sys.exit(f"no commands under {title!r}")
    return f'<div class="cmd"><pre tabindex="0"><code>{html.escape(code[1].rstrip(), quote=False)}</code></pre><button type="button" class="copy">Copy</button></div>'


def rows(title):
    lines = [l for l in section(title).splitlines() if l.startswith("|")]
    cells = [[c.strip().replace("\0", "|") for c in l.replace(r"\|", "\0").strip("|").split("|")] for l in lines]
    return cells[0], cells[2:]


def table(title):
    head, body = rows(title)
    th = "".join(f'<th scope="col">{inline(c)}</th>' for c in head)
    trs = "".join("<tr>" + "".join(f"<td>{inline(c)}</td>" for c in r) + "</tr>" for r in body)
    return f'<div class="scroll"><table><thead><tr>{th}</tr></thead><tbody>{trs}</tbody></table></div>'


def bullets(title):
    items = re.findall(r"^- (.+)$", section(title), re.M)
    return '<ul class="points">' + "".join(f"<li>{inline(i)}</li>" for i in items) + "</ul>"


def families():
    tabs, panels = "", ""
    for i, (title, key) in enumerate([("Debian family", "debian"), ("Fedora & RHEL family", "fedora"), ("Arch family", "arch"), ("openSUSE family", "opensuse")]):
        text = section(title)
        distros = re.findall(r'src="(docs/images/distros/[a-z]+)\.svg".*?<strong>(.+?)</strong>', text, re.S)
        note = re.search(r"^…(.+)$", text, re.M)[1]
        logos = "".join(f'<li><span class="logo" style="mask-image:url({p[5:]}.svg)"></span>{n}</li>' for p, n in distros)
        tabs += (f'                    <button role="tab" id="t-{key}" aria-controls="p-{key}" aria-selected="{"true" if i == 0 else "false"}">'
                 f'<strong>{html.escape(title)}</strong><span class="logos">' +
                 "".join(f'<span class="logo" style="mask-image:url({p[5:]}.svg)"></span>' for p, _ in distros) + "</span></button>\n")
        panels += (f'                <div class="family" role="tabpanel" id="p-{key}" aria-labelledby="t-{key}">\n'
                   f'                    <ul class="distros">{logos}</ul>\n                    <p>…{html.escape(note)}</p>\n                    {block(title)}\n                </div>\n')
    return tabs.rstrip("\n"), panels.rstrip("\n")


def catalogs():
    out = ""
    for name, count, what in rows("Where it finds apps")[1]:
        n = int(re.sub(r"\D", "", count))
        out += (f'                    <div><dt><span>{name.strip("`")}</span><i class="bar" style="width:{max(0.6, n / 10500 * 100):.1f}%"></i></dt>'
                f'<dd><span class="mono">{count.replace("~", "about ")} apps</span> {inline(what)}</dd></div>\n')
    return out.rstrip("\n")


def shells():
    out = ""
    for shell, cmd, where in rows("`brunton: command")[1]:
        out += (f'                        <p class="shell"><strong>{shell.strip("*")}</strong> {html.escape(where)}</p>\n'
                f'                        <div class="cmd"><pre tabindex="0"><code>{html.escape(cmd.strip("`"), quote=False)}</code></pre><button type="button" class="copy">Copy</button></div>\n')
    return out.rstrip("\n")


def changes():
    out, shut = "", False
    for line in changelog.splitlines()[1:]:
        if m := re.match(r"## v(\S+) — (\S+)", line):
            out += f'                <h3 class="version"><span>v{m[1]}</span> <time datetime="{m[2]}">{day(m[2])}</time></h3>\n'
        elif line.startswith("- "):
            out += ("" if shut else '                <ul class="points">\n') + f"                    <li>{inline(line[2:])}</li>\n"
            shut = True
            continue
        elif line and not line.startswith("#"):
            out += f"                <p>{inline(line)}</p>\n"
        if shut:
            out, shut = out + "                </ul>\n", False
    return (out + ("                </ul>" if shut else "")).rstrip("\n")


def day(iso):
    y, m, d = iso.split("-")
    return f"{['January','February','March','April','May','June','July','August','September','October','November','December'][int(m) - 1]} {int(d)}, {y}"


SITE = "https://brunton.nuevvo.com/"
jsonld = {"@context": "https://schema.org", "@graph": [
    {"@type": "Organization", "@id": SITE + "#nuevvo", "name": "Nuevvo", "legalName": "Nuevvo Webware P.C.", "url": "https://nuevvo.com/",
     "sameAs": ["https://x.com/nuevvo", "https://www.facebook.com/nuevvo"]},
    {"@type": "WebSite", "@id": SITE + "#website", "url": SITE, "name": "Brunton", "inLanguage": "en", "publisher": {"@id": SITE + "#nuevvo"}},
    {"@type": "SoftwareApplication", "@id": SITE + "#app", "name": "Brunton", "url": SITE, "description": DESCRIPTION, "softwareVersion": version,
     "datePublished": "2026-12-14", "dateModified": released, "applicationCategory": "UtilitiesApplication", "operatingSystem": "Linux",
     "processorRequirements": "x86_64, arm64", "license": "https://www.gnu.org/licenses/gpl-3.0.html", "isAccessibleForFree": True,
     "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"}, "downloadUrl": "https://github.com/fevangelou/brunton/releases/latest",
     "screenshot": [SITE + f"images/screenshots/brunton-{n}.png" for n in ("web", "web-dark", "web-details", "web-search", "tui", "cli")],
     "author": {"@id": SITE + "#nuevvo"}, "publisher": {"@id": SITE + "#nuevvo"}},
    {"@type": "SoftwareSourceCode", "name": "Brunton", "codeRepository": "https://github.com/fevangelou/brunton", "programmingLanguage": "Go",
     "license": "https://www.gnu.org/licenses/gpl-3.0.html", "targetProduct": {"@id": SITE + "#app"}}]}

# changes with the files it busts the caches of
assets = sorted((ROOT / "docs/assets").rglob("*.*")) + sorted((ROOT / "docs/images/screenshots").glob("*"))
stamp = hashlib.sha256(b"".join(p.read_bytes() for p in assets)).hexdigest()[:8]
tabs, panels = families()
values = {
    "description": DESCRIPTION, "stamp": stamp, "jsonld": json.dumps(jsonld, indent=2, ensure_ascii=False), "family-tabs": tabs, "family-panels": panels,
    "wordmark": re.search(r' d="([^"]+)"', (ROOT / "docs/images/logo/svg/brunton-wordmark-color.svg").read_text())[1],
    "catalogs": catalogs(), "shells": shells(), "changelog": changes(), "analytics": (ROOT / "tests/site/analytics.html").read_text().rstrip("\n"),
    "google": inline(re.search(r"^(The `google` catalog has .+)$", readme, re.M)[1]),
}
makers = {"block": block, "table": table, "list": bullets}


def fill(m):
    kind, _, arg = m[1].partition(":")
    return makers[kind](arg) if arg else values[kind]


page = re.sub(r"\{\{(.+?)\}\}", fill, (ROOT / "tests/site/index.template.html").read_text())
plain = re.sub(r"<table>.*?</table>\n+|<p>.*?</p>\n+|^!\[[^\n]*\n+|^\*Also available as MP4[^\n]*\n+", "", readme, flags=re.S | re.M)
llms = f"# Brunton\n\n> {DESCRIPTION}\n\nLatest version: {version}, released {released}. The rest of this file is the project's README.\n\n" + plain.split("# Brunton\n", 1)[1].lstrip()

stale = False
for path, content in {"docs/index.html": page, "docs/llms.txt": llms}.items():
    file = ROOT / path
    if not file.exists() or file.read_text() != content:
        if "--check" in sys.argv:
            print(f"{path} is out of date: run tests/build-site.py")
            stale = True
        else:
            file.write_text(content)
            print("wrote", path)
sys.exit(stale)
