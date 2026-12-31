# relik

Manage persistent Kali Linux containers from a single self-contained binary.

`relik` is a Go rewrite of the original shell script. It creates persistent
Docker or Podman containers named `relik-<name>`, mounts host directories into
them, and uses a preconfigured Kali image with common tools installed.

## Features

- Single static binary for Linux, macOS, and Windows (`amd64` and `arm64`).
- Persistent containers with `enter`, `exec`, `start`, `stop`, `rm`, `list`,
  `info`, cloning, and clone-image pruning.
- `pull` to fetch or refresh the configured container image from the registry
  before creating new containers.
- Best-effort "new image available" notices on `info`, `list`, `enter`, `start`,
  and `agent opencode` when the registry tag has a newer digest (disable with
  `RELIK_NO_UPDATE_CHECK=1`).
- Non-interactive command execution with `exec` (working directory, environment
  variables, stdin, and automatic TTY detection) for scripts and external agent
  harnesses.
- Run the OpenCode agent inside a container with `relik agent opencode [NAME]`,
  installing the pinned OpenCode binary on first use and importing credentials
  from the host when available.
- Preconfigured Kali image with `kali-linux-headless`, `tmux`, `neovim`,
  `atuin`, `zsh`, Firefox ESR, and a NoVNC desktop stack (TigerVNC, Xfce,
  noVNC, websockify).
- Optional NoVNC web desktop with a generated password, published only on
  `127.0.0.1`, and automatic geometry/HiDPI scaling for 4K and similar screens.
- Firefox ESR policies, managed bookmarks, and checksum-verified security
  extensions.
- Repeatable host mounts and a read-only resources directory mounted into
  containers at `/opt/relik/resources`.
- Optional full-session logging to timestamped host files.
- Standalone [`lootbox`](https://github.com/ParallaxNorth/lootbox): a pentest
  environment and loot store for hosts (IP/URL), credentials, and listener
  settings, with a modern TUI, workspaces, and optional at-rest encryption.
- First-run configuration wizard and TOML configuration with host timezone
  inheritance.
- Works with Docker on Linux, macOS, and Windows, and with Podman including
  rootless Podman on Linux. On Linux, if a `docker info` probe reports a
  permission error, relik runs its Docker commands through `sudo docker`.
  Rootless Podman is always invoked directly as the current user (never
  through `sudo`) with `--userns=keep-id` so bind mounts and session logging
  stay writable, and SELinux labeling is disabled automatically when SELinux
  is enforcing.
- New containers run as a passwordless non-root `relik` user with automatic
  login and passwordless `sudo`, so tools such as Chromium keep their sandbox
  enabled while privileged commands remain available via `sudo`.

## Install

Download a prebuilt binary from
[GitHub Releases](https://github.com/ParallaxNorth/relik/releases/latest), or
install with Go:

```sh
go install github.com/ParallaxNorth/relik@latest
```

Requirements: Docker Engine or Docker Desktop (with the `docker` CLI on
`PATH`, and on Linux either membership in the `docker` group or `sudo`), or
Podman with the `podman` CLI on `PATH` (rootless Podman on Linux needs no
root or `sudo`). When both CLIs are installed, Docker is preferred; set
`RELIK_CONTAINER_RUNTIME=podman` to select Podman explicitly.

The default image `ghcr.io/parallaxnorth/relik:latest` is pulled automatically
on first use. See the [Installation guide](https://github.com/ParallaxNorth/relik/wiki/Installation)
for platform archive names, Docker permissions, image visibility, and local
image builds.

## Quick start

```sh
# Show help (no arguments)
relik

# First run configures defaults and enters the default container
relik shell

# Create/start/enter a named container
relik enter work

# Run a command inside a container
relik exec work -- id
relik exec work --workdir /home/relik --env FOO=bar -- sh -c 'echo "$FOO"'

# Run OpenCode inside a container with host credentials imported
relik --mount "$PWD:$PWD" agent opencode work

# Pull/update the configured image for new containers
relik pull

# Manage it
relik info work
relik stop work
relik rm work

# Create a container with a host mount
relik --mount ~/Projects:/Projects enter work

# Create a container with the NoVNC web desktop
relik --vnc enter desktop
relik vnc desktop --open

# Record an interactive session and save logging as enabled for the container
relik enter work --logging
```

## Documentation

The full user guide is on the
[relik GitHub Wiki](https://github.com/ParallaxNorth/relik/wiki):

- [Home / Guide overview](https://github.com/ParallaxNorth/relik/wiki/Home)
- [Installation](https://github.com/ParallaxNorth/relik/wiki/Installation): requirements, release archives, Docker setup, container image builds
- [Quick Start](https://github.com/ParallaxNorth/relik/wiki/Quick-Start): first run and common tasks
- [Commands and Flags](https://github.com/ParallaxNorth/relik/wiki/Commands-and-Flags): CLI reference, aliases, precedence, and mount syntax
- [Configuration](https://github.com/ParallaxNorth/relik/wiki/Configuration): TOML reference, environment variables, data directories, timezone, and resources
- [Containers and Workflows](https://github.com/ParallaxNorth/relik/wiki/Containers-and-Workflows): lifecycle, persistent workspaces, mounts, clones, and pruning
- [NoVNC Desktop](https://github.com/ParallaxNorth/relik/wiki/NoVNC-Desktop): enabling the desktop, 4K/HiDPI auto-detection, scaling, security, and overrides
- [Session Logging](https://github.com/ParallaxNorth/relik/wiki/Session-Logging): recording shells to host files
- [Firefox and Included Tools](https://github.com/ParallaxNorth/relik/wiki/Firefox-and-Tools): image packages, Firefox policies/extensions, zsh, Atuin, and desktop menu
- [Lootbox](https://github.com/ParallaxNorth/relik/wiki/Lootbox): standalone pentest environment and loot store with workspaces, encryption, and a TUI
- [Troubleshooting](https://github.com/ParallaxNorth/relik/wiki/Troubleshooting): Docker, mounts, NoVNC, logging, config, and clone issues
- [Development and Releases](https://github.com/ParallaxNorth/relik/wiki/Development-and-Releases): build targets, project layout, CI, and release process

## Default image

The Dockerfile lives in [`image/Dockerfile`](image/Dockerfile). The image is
based on `kalilinux/kali-rolling` and includes Kali headless tooling, zsh,
tmux, neovim, Atuin, Firefox ESR, the NoVNC desktop stack, the standalone
`lootbox` binary, and preconfigured policies/bookmarks/extensions. See the
[Firefox and Included Tools](https://github.com/ParallaxNorth/relik/wiki/Firefox-and-Tools)
wiki page and [`image/Dockerfile`](image/Dockerfile) for the full list and
build-time steps.

## Development

```sh
make build     # build ./relik for the current platform
make test      # Go tests
make vet       # go vet ./...
make notices   # regenerate THIRD_PARTY_NOTICES
make update-pins # update pinned OpenCode, Atuin, lootbox, and Firefox extension versions/checksums
make cross     # cross-compile release targets into dist/
make image     # build the container image locally (auto-uses docker or podman; override with CONTAINER_RUNTIME)
```

CI checks formatting, vet, tests, notices, builds, and cross-compilation.
Pushing a `v*` tag runs GoReleaser. The image workflow publishes the
multi-arch container image for image changes on `master`, version tags,
manual runs, and a weekly rebuild. See the
[Development and Releases](https://github.com/ParallaxNorth/relik/wiki/Development-and-Releases)
wiki page for details and the full project layout.

## Responsible use

relik is intended for authorized security testing, lab work, and education.
You are responsible for complying with all applicable laws and obtaining
permission before testing systems you do not own. The software is provided
"as is", without warranty of any kind, as described in the license.

## License

relik is licensed under the [Apache License, Version 2.0](LICENSE).
Copyright 2026 ParallaxNorth. See [`LICENSE`](LICENSE), [`NOTICE`](NOTICE),
and [`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES) for license, attribution, and
dependency notices. Container image third-party notices are in
[`image/CONTAINER-NOTICES`](image/CONTAINER-NOTICES) and
[`image/licenses/`](image/licenses/).
