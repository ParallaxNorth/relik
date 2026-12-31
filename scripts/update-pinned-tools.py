#!/usr/bin/env python3
"""Update pinned tool releases and Firefox extension checksums in relik."""

import argparse
import json
import os
import re
import sys
import time
import urllib.request
from pathlib import Path
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parent.parent

OPENCODE_GO = "internal/agent/opencode.go"
DOCKERFILE = "image/Dockerfile"
NOTICES = "image/CONTAINER-NOTICES"
FIREFOX_POLICIES = "image/firefox-policies.json"

EXTENSIONS = [
    {"key": "foxyproxy_standard", "slug": "foxyproxy-standard", "label": "FoxyProxy Standard"},
    {"key": "uaswitcher", "slug": "uaswitcher", "label": "User-Agent Switcher"},
    {"key": "cookie_editor", "slug": "cookie-editor", "label": "Cookie-Editor"},
    {
        "key": "multi_account_containers",
        "slug": "multi-account-containers",
        "label": "Multi-Account Containers",
    },
    {"key": "dotgit", "slug": "dotgit", "label": "DotGit"},
    {"key": "jsonview", "slug": "jsonview", "label": "JSONView"},
    {"key": "retire_js", "slug": "retire-js", "label": "Retire.js"},
    {"key": "hackbar", "slug": "hackbar", "label": "HackBar"},
]


def fetch_json(url):
    headers = {
        "User-Agent": "relik-pinned-tools-updater",
        "Accept": "application/vnd.github+json, application/json",
    }
    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    if token and url.startswith("https://api.github.com/"):
        headers["Authorization"] = f"Bearer {token}"
    last_error = None
    for attempt in range(3):
        try:
            request = urllib.request.Request(url, headers=headers)
            with urllib.request.urlopen(request, timeout=60) as response:
                return json.load(response)
        except Exception as exc:  # noqa: BLE001 - retry transient network errors
            last_error = exc
            if attempt < 2:
                time.sleep(2 ** attempt)
    raise RuntimeError(f"failed to fetch {url}: {last_error}")


def github_release(repo):
    release = fetch_json(f"https://api.github.com/repos/{repo}/releases/latest")
    tag = str(release.get("tag_name") or "").strip()
    if not tag:
        raise RuntimeError(f"{repo}: latest release has no tag_name")
    version = tag[1:] if tag.startswith("v") else tag
    assets = {}
    for asset in release.get("assets") or []:
        name = asset.get("name")
        if name:
            assets[name] = asset
    return version, assets


def github_asset_sha(repo, assets, name):
    asset = assets.get(name)
    if not asset:
        raise RuntimeError(f"{repo}: release asset {name!r} not found")
    digest = str(asset.get("digest") or "")
    if not digest.startswith("sha256:"):
        raise RuntimeError(f"{repo}: release asset {name!r} has no sha256 digest")
    sha = digest.split(":", 1)[1].lower()
    if not re.fullmatch(r"[0-9a-f]{64}", sha):
        raise RuntimeError(f"{repo}: release asset {name!r} has invalid sha256 digest {digest!r}")
    return sha


def github_linux_assets(repo, names):
    version, release_assets = github_release(repo)
    result = {}
    for arch, asset_name in names.items():
        resolved_name = asset_name.format(version=version)
        result[arch] = (resolved_name, github_asset_sha(repo, release_assets, resolved_name))
    return version, result


def amo_extension(ext):
    data = fetch_json(f"https://addons.mozilla.org/api/v5/addons/addon/{ext['slug']}/")
    current = data.get("current_version") or {}
    version = str(current.get("version") or "").strip()
    file_info = current.get("file") or {}
    url = str(file_info.get("url") or "").strip()
    digest = str(file_info.get("hash") or "")
    if not version or not url:
        raise RuntimeError(f"AMO {ext['slug']}: missing current version or file URL")
    if not digest.startswith("sha256:"):
        raise RuntimeError(f"AMO {ext['slug']}: file has no sha256 hash")
    sha = digest.split(":", 1)[1].lower()
    if not re.fullmatch(r"[0-9a-f]{64}", sha):
        raise RuntimeError(f"AMO {ext['slug']}: invalid sha256 hash {digest!r}")
    filename = urlparse(url).path.rsplit("/", 1)[-1]
    if not filename.startswith(ext["key"] + "-") or not filename.endswith(".xpi"):
        raise RuntimeError(f"AMO {ext['slug']}: unexpected filename {filename!r}")
    return {
        "version": version,
        "filename": filename,
        "url": url,
        "sha256": sha,
    }


def sub_once(pattern, replacement, text, description):
    if isinstance(pattern, str):
        pattern = re.compile(pattern)
    updated, count = pattern.subn(replacement, text, count=1)
    if count != 1:
        raise RuntimeError(f"could not update {description}")
    return updated


def update_opencode(text, version, assets):
    text = sub_once(
        r'(const OpenCodeVersion = ")[^"]+(")',
        lambda match: match.group(1) + version + match.group(2),
        text,
        "OpenCode version",
    )
    for arch, (filename, sha) in assets.items():
        pattern = re.compile(
            r'("'
            + re.escape(arch)
            + r'"\s*:\s*\{\s*File:\s*")[^"]+(",\s*SHA256:\s*")[0-9a-fA-F]{64}(")'
        )
        text = sub_once(
            pattern,
            lambda match, f=filename, s=sha: match.group(1) + f + match.group(2) + s + match.group(3),
            text,
            f"OpenCode {arch} asset",
        )
    return text


def update_dockerfile_tool(text, arg_name, version, assets, start_marker, end_marker, description):
    start = text.find(start_marker)
    if start < 0:
        raise RuntimeError(f"could not find {start_marker!r} in {DOCKERFILE}")
    end = text.find(end_marker, start + len(start_marker))
    if end < 0:
        raise RuntimeError(f"could not find {end_marker!r} after {start_marker!r} in {DOCKERFILE}")
    section = text[start:end]
    section = sub_once(
        r"(ARG " + re.escape(arg_name) + r"=)[^\s]+",
        lambda match: match.group(1) + version,
        section,
        f"{description} version",
    )
    for arch, (_filename, sha) in assets.items():
        pattern = re.compile(
            r"(\b"
            + re.escape(arch)
            + r'\)\s*\\?\s*asset="[^"]+")'
            + r'(;\s*\\?\s*sha256=")[0-9a-fA-F]{64}(")'
        )
        section = sub_once(
            pattern,
            lambda match, s=sha: match.group(1) + match.group(2) + s + match.group(3),
            section,
            f"{description} {arch} checksum",
        )
    return text[:start] + section + text[end:]


def update_notices_tool_versions(notices, atuin_version, lootbox_version):
    notices = sub_once(
        r"(Atuin )[^\s]+( is installed from a pinned release archive on GitHub)",
        lambda match: match.group(1) + atuin_version + match.group(2),
        notices,
        "Atuin notice version",
    )
    notices = sub_once(
        r"(https://github\.com/atuinsh/atuin/releases/tag/v)[^\s)]+",
        lambda match: match.group(1) + atuin_version,
        notices,
        "Atuin notice release URL",
    )
    notices = sub_once(
        r"(Lootbox )[^\s]+( is the standalone application)",
        lambda match: match.group(1) + lootbox_version + match.group(2),
        notices,
        "Lootbox notice version",
    )
    return notices


def update_firefox(dockerfile, notices, policies, extensions):
    for ext in EXTENSIONS:
        key = ext["key"]
        info = extensions[key]
        pattern = re.compile(
            r"(curl -fsSL --retry 3 -o )("
            + re.escape(key)
            + r"-[^\s]+\.xpi)( \\\n\s+)(https://addons\.mozilla\.org/firefox/downloads/file/\d+/[^\s;]+);"
        )
        match = pattern.search(dockerfile)
        if not match:
            raise RuntimeError(f"could not find Firefox extension download for {key} in {DOCKERFILE}")
        old_filename = match.group(2)
        dockerfile = sub_once(
            pattern,
            lambda m, n=info: m.group(1) + n["filename"] + m.group(3) + n["url"] + ";",
            dockerfile,
            f"Firefox {key} download",
        )
        hash_pattern = re.compile(
            r"(echo ')[0-9a-fA-F]{64}(  )"
            + re.escape(key)
            + r"-[^'\n]+\.xpi(' >{1,2} SHA256SUMS;)"
        )
        dockerfile = sub_once(
            hash_pattern,
            lambda m, n=info: m.group(1) + n["sha256"] + m.group(2) + n["filename"] + m.group(3),
            dockerfile,
            f"Firefox {key} checksum",
        )
        notices = notices.replace(old_filename, info["filename"])
        policies = policies.replace(old_filename, info["filename"])
        notices = sub_once(
            r"(- " + re.escape(ext["label"]) + r" )[^\s(]+",
            lambda match, n=info: match.group(1) + n["version"],
            notices,
            f"Firefox {ext['label']} notice version",
        )
    return dockerfile, notices, policies


def load_files(root):
    paths = [OPENCODE_GO, DOCKERFILE, NOTICES, FIREFOX_POLICIES]
    return {name: (root / name).read_text(encoding="utf-8") for name in paths}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--check",
        action="store_true",
        help="report pending updates without writing files; exit 1 when updates are available",
    )
    parser.add_argument(
        "--root",
        type=Path,
        default=ROOT,
        help="repository root to update (default: script parent directory)",
    )
    args = parser.parse_args(argv)
    root = args.root.resolve()

    opencode_version, opencode_assets = github_linux_assets(
        "anomalyco/opencode",
        {
            "x64": "opencode-linux-x64.tar.gz",
            "arm64": "opencode-linux-arm64.tar.gz",
        },
    )
    atuin_version, atuin_assets = github_linux_assets(
        "atuinsh/atuin",
        {
            "amd64": "atuin-x86_64-unknown-linux-musl.tar.gz",
            "arm64": "atuin-aarch64-unknown-linux-musl.tar.gz",
        },
    )
    lootbox_version, lootbox_assets = github_linux_assets(
        "ParallaxNorth/lootbox",
        {
            "amd64": "lootbox_{version}_linux_amd64.tar.gz",
            "arm64": "lootbox_{version}_linux_arm64.tar.gz",
        },
    )
    extensions = {ext["key"]: amo_extension(ext) for ext in EXTENSIONS}

    original = load_files(root)
    updated = dict(original)
    updated[OPENCODE_GO] = update_opencode(
        original[OPENCODE_GO], opencode_version, opencode_assets
    )
    dockerfile = update_dockerfile_tool(
        original[DOCKERFILE],
        "ATUIN_VERSION",
        atuin_version,
        atuin_assets,
        "ARG ATUIN_VERSION=",
        "ARG LOOTBOX_VERSION=",
        "Atuin",
    )
    dockerfile = update_dockerfile_tool(
        dockerfile,
        "LOOTBOX_VERSION",
        lootbox_version,
        lootbox_assets,
        "ARG LOOTBOX_VERSION=",
        "COPY image/zshrc",
        "Lootbox",
    )
    notices = update_notices_tool_versions(original[NOTICES], atuin_version, lootbox_version)
    dockerfile, notices, policies = update_firefox(
        dockerfile, notices, original[FIREFOX_POLICIES], extensions
    )
    updated[DOCKERFILE] = dockerfile
    updated[NOTICES] = notices
    updated[FIREFOX_POLICIES] = policies

    changed = [name for name in updated if updated[name] != original[name]]
    if changed:
        if args.check:
            print("Updates available:", file=sys.stderr)
            for name in changed:
                print(f"  {name}", file=sys.stderr)
            return 1
        for name in changed:
            (root / name).write_text(updated[name], encoding="utf-8")
            print(f"Updated {name}")
    else:
        print("All pinned tools are up to date.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
