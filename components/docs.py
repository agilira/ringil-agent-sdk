#!/usr/bin/env python3
"""Writes the components' README and changelog the app shows, the projects'
own at the version installed (22/12, Antonio: the originals):

    python3 -I components/docs.py ffmpeg 9.1
    python3 -I components/docs.py python 3.14.11
    python3 -I components/docs.py office 0.92.0-1

into cmd/ringil/extensions/<name>/. Python's are reStructuredText: turned
into Markdown, the words untouched.

Copyright (c) 2026 AGILira - A. Giordano
SPDX-License-Identifier: MPL-2.0
"""
import pathlib
import re
import sys
import urllib.request

RAW = "https://raw.githubusercontent.com/"


def fetch(path):
    with urllib.request.urlopen(RAW + path, timeout=60) as r:
        return r.read().decode()


def blocks(text):
    """RST's literal blocks (after ::) fenced, comments and directives out."""
    out, lines, i = [], text.split("\n"), 0
    while i < len(lines):
        line = lines[i]
        i += 1
        if line.startswith(".. ") or line == "..":
            while i < len(lines) and lines[i].startswith("   "):
                i += 1
            continue
        if not line.rstrip().endswith("::"):
            out.append(line)
            continue
        out.append(line.rstrip()[:-1])
        body = []
        while i < len(lines) and (not lines[i].strip() or lines[i].startswith("   ")):
            body.append(lines[i][3:].removeprefix(" "))
            i += 1
        out += ["", "```", *"\n".join(body).strip("\n").split("\n"), "```", ""]
    return "\n".join(out)


def markdown(rst):
    names = dict(re.findall(r"^\.\. _([^:\n]+): (\S+)$", rst, re.M))
    s = blocks(rst)
    s = re.sub(r"^(.+)\n={4,}$", r"# \1", s, flags=re.M)
    s = re.sub(r"^(.+)\n-{4,}$", r"## \1", s, flags=re.M)
    s = re.sub(r"^(.+)\n\^{4,}$", r"### \1", s, flags=re.M)
    s = re.sub(r":cve:`([^`]+)`", r"[CVE-\1](https://www.cve.org/CVERecord?id=CVE-\1)", s)
    s = re.sub(r":(?:gh|issue):`([^`]+)`", r"[gh-\1](https://github.com/python/cpython/issues/\1)", s)
    s = re.sub(r":rfc:`(\d+)`", r"[RFC \1](https://www.rfc-editor.org/rfc/rfc\1)", s)
    s = re.sub(r":pep:`(\d+)`", r"[PEP \1](https://peps.python.org/pep-\1/)", s)
    s = re.sub(r":[a-z:-]+:`[!~]?([^`<]+?)(?:\s*<[^`>]+>)?`", lambda m: "`" + m[1] + "`", s)
    s = re.sub(r"`([^`<]+?)\s*<([^`>]+)>`__?", lambda m: f"[{' '.join(m[1].split())}]({''.join(m[2].split())})", s)
    s = re.sub(r"(?<!`)`([^`\n]+)`_(?!_)", lambda m: f"[{m[1]}]({names[m[1]]})" if m[1] in names else m[1], s)
    s = re.sub(r"(?<!`)``(?!`)", "`", s)
    return re.sub(r"\n{3,}", "\n\n", s).strip() + "\n"


def python_news(rst):
    """The entries of Misc/NEWS.d, under their sections."""
    sections = {}
    for entry in re.split(r"^\.\.$", rst, flags=re.M):
        section = re.search(r"^\.\. section: (.+)$", entry, re.M)
        body = markdown(entry).strip()
        if section and body:
            about = []
            for kind, number in re.findall(r"^\.\. (gh-issue|bpo|cve): (\S+)$", entry, re.M):
                if kind == "cve":
                    about.append(f"[{number}](https://www.cve.org/CVERecord?id={number})")
                elif kind == "bpo":
                    about.append(f"[bpo-{number}](https://bugs.python.org/issue{number})")
                else:
                    about.append(f"[gh-{number}](https://github.com/python/cpython/issues/{number})")
            if about:
                body = ", ".join(about) + ": " + body
            sections.setdefault(section[1], []).append("- " + body.replace("\n", "\n  "))
    return "".join(f"\n## {name}\n\n" + "\n".join(items) + "\n" for name, items in sections.items())


def ffmpeg(version):
    tag = "FFmpeg/FFmpeg/n" + version
    log = fetch(tag + "/Changelog")
    own = log[log.index(f"version {version}:"):]
    own = own[own.index("\n") : own.index("\nversion ")].strip()
    return fetch(tag + "/README.md"), (
        f"# FFmpeg {version}\n\n{own}\n\n[All versions](https://github.com/FFmpeg/FFmpeg/blob/n{version}/Changelog)\n")


def python(version):
    tag = "python/cpython/v" + version
    return markdown(fetch(tag + "/README.rst")), (
        f"# Python {version}\n{python_news(fetch(f'{tag}/Misc/NEWS.d/{version}.rst'))}"
        f"\n[All versions](https://docs.python.org/3/whatsnew/changelog.html)\n")


def office(version):
    """What it is and its licences: how to program with it (100 KB) is left out."""
    tag = "agilira/office-open-xml-viewer/ringil-" + version
    own = version.split("-")[0]
    readme, log = fetch(tag + "/README.md"), fetch(tag + "/CHANGELOG.md")
    log = log[log.index(f"## {own} "):]
    log = log[log.index("\n"): log.index("\n## ")].strip()
    about = readme[readme.index("\n# ") + 1: readme.index("| DOCX |")]
    licences = readme[readme.index("## License"):]
    licences = licences.replace("(./", f"(https://github.com/agilira/office-open-xml-viewer/blob/ringil-{version}/")
    licences = re.sub(r"\[([^]]+)\]\(#[^)]+\)", r"\1", licences)  # sections left out
    about = re.sub(r"^\[!\[.*\n", "", about, flags=re.M)  # the badges: pictures of the network
    return re.sub(r"\n{3,}", "\n\n", about + "\n" + licences), (
        f"# Office Viewer {version}\n\n{log}\n\n"
        f"[All versions](https://github.com/yukiyokotani/office-open-xml-viewer/blob/v{own}/CHANGELOG.md)\n")


if __name__ == "__main__":
    name, version = sys.argv[1:]
    readme, changelog = {"ffmpeg": ffmpeg, "python": python, "office": office}[name](version)
    to = pathlib.Path("cmd/ringil/extensions") / name
    to.mkdir(parents=True, exist_ok=True)
    (to / "README.md").write_text(readme)
    (to / "CHANGELOG.md").write_text(changelog)
