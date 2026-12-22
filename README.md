# relik

Manage persistent Kali Linux containers from a single self-contained binary.

`relik` is a Go rewrite of the original shell script. It creates named Docker
containers (`relik-<name>`) that persist after you exit, lets you mount any
host directory you want, and uses a preconfigured Kali image with common tools
already installed.

## Features

- Single static binary for Linux, macOS, and Windows (`amd64` and `arm64`).
- Preconfigured Kali image with `kali-linux-headless`, `tmux`, `neovim`,
  `atuin`, `iputils-ping`, `arsenal-ng`, `tealdeer`, `htop`, `openvpn`, `zsh`,
  `firefox-esr`, and a NoVNC desktop stack (TigerVNC, noVNC, websockify,
  openbox, and xterm).
- Optional NoVNC web desktop, disabled by default. Enable it for a new
  container with `--vnc`, or automatically for all new containers with
  `vnc = true` in the configuration. Each container gets a random VNC
  password and a port published only on `127.0.0.1`; the container info file
  and `relik info` show the URL, port, and password.
- Firefox ESR preconfigured with enterprise policies, managed bookmarks, and
  pinned security extensions (FoxyProxy, User-Agent Switcher, Cookie-Editor,
  Multi-Account Containers, DotGit, JSONView, Retire.js, and HackBar).
- Zsh with a two-line prompt (current time with timezone and git status),
  useful aliases, and a local-only Atuin history preloaded with a built-in
  pentest command cheatsheet.
- `lootbox` (aliased to `lb`): a pentest environment and loot store for
  `LB_TARGET`, `LB_DOMAIN`, `LB_USER`/`LB_PASS`, `LHOST`, and `LPORT`, with
  CLI commands and a light TUI. The `LB_*` names avoid clashing with standard
  POSIX and tool variables.
- New containers inherit the host's timezone (or a configured override).
- First-run configuration wizard and a TOML configuration file
  (`~/.config/relik/relik.conf`).
- Resources directory (`~/.local/share/relik/resources`) created on first run
  and mounted read-only at `/opt/relik/resources` (also added to `PATH`) in
  new containers. Its location can be changed or the mount disabled in config.
- Optional session logging with `-l` / `--logging`: full interactive shell
  sessions are written to timestamped files on the host under
  `~/.local/share/relik/<name>/logs/`.
- Repeatable `--mount` / `-v` flag for additional bind mounts.
- Colored output controlled with `--color auto|always|never` and `NO_COLOR`.
- Persistent containers, cloning, clone images, listing, and pruning.
- Works with Docker on Linux, macOS, and Windows; on Linux it automatically
  falls back to `sudo docker` when the current user cannot access the Docker
  socket.
- If `/dev/net/tun` is unavailable on the Docker host, container creation
  retries without the VPN device and prints a warning (VPN support inside the
  container will be unavailable in that case).

## Install

### Prebuilt binary (recommended)

Download the archive for your OS and CPU from
[GitHub Releases](https://github.com/ParallaxNorth/relik/releases/latest),
unpack it, and put `relik` somewhere on your `PATH`.

Linux/macOS example:

```sh
# Replace VERSION with the release tag, e.g. v1.0.0; the asset uses the version without the leading v.
VERSION=v1.0.0
curl -LO "https://github.com/ParallaxNorth/relik/releases/download/${VERSION}/relik_${VERSION#v}_linux_amd64.tar.gz"
tar -xzf "relik_${VERSION#v}_linux_amd64.tar.gz"
sudo install -m 0755 relik /usr/local/bin/relik
```

On Windows, download the `.zip` asset, extract `relik.exe`, and add its
directory to `PATH`.

### With Go

```sh
go install github.com/ParallaxNorth/relik@latest
```

### Requirements

- Docker Engine or Docker Desktop installed and running.
- The `docker` CLI on your `PATH`.
- On Linux, either membership in the `docker` group or `sudo` available.
- The configured image is pulled automatically the first time it is needed:
  `ghcr.io/parallaxnorth/relik:latest`.

> **Image visibility:** the container image is published to GitHub Container
> Registry by the `Container Image` workflow. If this is the first publish for
> the repository, make sure the `relik` package visibility is set to
> **Public** in the repository's package settings (or on the package page:
> Package settings -> Change visibility -> Public). Otherwise Docker pulls will
> require `docker login ghcr.io`.

You can also build the image locally:

```sh
make image
# or
docker build -f image/Dockerfile -t ghcr.io/parallaxnorth/relik:latest .
```

## Usage

```text
relik [COMMAND] [NAME]
```

If `COMMAND` is omitted, `NAME` is entered (created/started if needed).
`NAME` defaults to `default`.

| Command | Aliases | Description |
| --- | --- | --- |
| `enter [NAME]` | `shell` | Enter a container, creating/starting it if needed (default) |
| `start [NAME]` | `create`, `up` | Create if needed and start a container |
| `stop [NAME]` | | Stop a container |
| `rm [NAME]` | `delete`, `remove`, `destroy` | Delete a container (logs are kept) |
| `info [NAME]` | | Show status, NoVNC URL/port/password, logging, resources, and mounts |
| `vnc [NAME]` | `novnc` | Show the VNC web desktop URL and password (`--open` opens it in a browser) |
| `clone <SRC> <NEW>` | | Clone a container into a new stopped container and image |
| `list` | `ls`, `ps` | List relik containers |
| `clones` | `list-clones` | List only clone containers |
| `images` | `list-images` | List clone images |
| `image list` | `image ls` | List clone images |
| `image rm <NAME\|IMAGE>` | `image delete`, `image remove` | Remove a clone image |
| `image prune` | | Remove unused clone images |
| `rmi <NAME\|IMAGE>` | | Remove a clone image |
| `prune` | | Remove unused clone images |
| `config` | | Show the configuration (runs first-run setup if needed) |
| `config init` | | Run the interactive configuration helper (`--force` to overwrite) |
| `config show` | | Show the current configuration |
| `version` | | Print version information |
| `help` | | Show help |

### Options

Global flags can be placed before or after the subcommand:

| Flag | Description |
| --- | --- |
| `-v, --mount HOST:CONTAINER[:MODE]` | Bind mount a host path into new containers. Repeatable. A bare `HOST` mounts at `/mnt/<basename>`. `MODE` can be `ro` or `rw`. |
| `-l, --logging` | Log the session output to a timestamped file under `~/.local/share/relik/<name>/logs/` on `start` and `enter`. `--logging=false` explicitly disables it. |
| `--vnc` | Enable the NoVNC web desktop for new containers (default `false`). Use `--vnc=false` to override `vnc = true` in the config for one container. |
| `--image IMAGE` | Image used when creating new containers (default `ghcr.io/parallaxnorth/relik:latest`). Also settable via `RELIK_IMAGE`. |
| `--shell SHELL` | Shell for `enter`: `auto` (default), `zsh`, `bash`, or `sh`. With `auto`, zsh is preferred if present. |
| `--color MODE` | `auto` (default), `always`, or `never`. `auto` disables colors when output is not a terminal. `NO_COLOR` is respected. |
| `--version` | Print the version. |

Option precedence is: explicit flag, then environment variable (for the image),
then saved configuration, then built-in defaults. The logging setting stored in
a container's info file is used when neither `-l` nor `--logging=false` is
passed on `enter` or `start`.

Interactive shells pass `--detach-keys ctrl-^` to Docker so Docker's default
`Ctrl-P` detach prefix does not swallow Ctrl-P before it reaches the container
shell. Set `RELIK_DOCKER_DETACH_KEYS` to override the detach sequence.

Mounts are applied when a container is created. Default mounts from the config
and `--mount` flags are merged (a later mount with the same container target
overrides an earlier one). If the container already exists, CLI mount flags are
ignored with a warning; remove and recreate the container to change its mounts.

### Examples

```sh
# Create/start/enter the default container
relik

# Work with a named container
relik work
relik enter work
relik info work
relik vnc work --open
relik stop work
relik rm work

# Mount a host directory when creating a container
relik --mount ~/Projects/CTF:/CTF enter ctf
relik enter ctf -v ~/wordlists:/wordlists:ro
relik start scratch --mount ~/scratch

# Create a container with the NoVNC web desktop enabled
relik --vnc enter desktop

# Log an interactive session to the host
relik enter work --logging
relik start work -l
relik enter work --logging=false

# Clone a container and manage the resulting clone image
relik clone work work-backup
relik clones
relik images
relik image rm work-backup
relik prune

# Configure defaults
relik config
relik config init --force

# Use a different image for new containers
relik --image ghcr.io/parallaxnorth/relik:latest start fresh

# Control colors
relik --color always list
relik --color never list
NO_COLOR=1 relik list
```

## Configuration

On first run, if the configuration file does not exist, `relik` starts an
interactive setup helper when stdin is a terminal. It asks for the default
image, an optional timezone override, whether to enable logging and VNC,
whether to mount a resources directory and where it is, and any default
mounts. In a non-interactive environment the defaults are saved without
prompting. Run `relik config init` (or `relik config init --force` to
overwrite) to change settings later.

The configuration file is TOML, stored at the platform user config directory:

- Linux: `~/.config/relik/relik.conf`
- macOS: `~/Library/Application Support/relik/relik.conf`
- Windows: `%AppData%\relik\relik.conf`

Set `RELIK_CONFIG` to use a different config file path. Example:

```toml
# relik configuration
image = "ghcr.io/parallaxnorth/relik:latest"
default_mounts = ["~/Projects/CTF:/CTF:ro"]
logging = false
# Set to true to enable the NoVNC web desktop automatically for new containers.
vnc = false
# IANA timezone override for new containers; empty uses the host timezone.
timezone = ""

[resources]
  enabled = true
  dir = "~/Projects/kali-resources"
```

### Container timezone

When a container is created, `relik` detects the host timezone (from `TZ`,
`/etc/localtime`, or `/etc/timezone`) and sets `TZ` in the container so its
shell and applications use the same local time. The prompt shows the timezone
abbreviation alongside the time. To use a fixed timezone for new containers
instead of the host's, set `timezone` to an IANA name such as
`America/New_York`; leave it empty to follow the host. Existing containers keep
the `TZ` they were created with.

### Resources directory

On first run `relik` creates `~/.local/share/relik/resources` (or
`<data-dir>/resources`). Put your own binaries and scripts there; new
containers mount it read-only at `/opt/relik/resources`, and that directory
is prepended to `PATH` in the default zsh configuration. Use
`resources.enabled = false` to disable the mount or `resources.dir` to point at
another directory.

Relik data (resources, per-container info files, and logs) lives in the
platform data directory, which is `~/.local/share/relik` on Linux. Set
`RELIK_DATA_DIR` to override the full `relik` data directory path.

Per-container metadata is written to `<data-dir>/<name>/info.json` with mode
`0600` (it contains the VNC password). Each container's log directory is
`<data-dir>/<name>/logs` with mode `0700`.

## NoVNC and container info

The NoVNC web desktop is disabled by default. Enable it for a new container
with the `--vnc` flag:

```sh
relik --vnc enter work
relik start work --vnc
```

To enable NoVNC automatically for all new containers, set `vnc = true` in
the configuration (or answer yes in the setup helper). `--vnc=false` on
`start` or `enter` overrides `vnc = true` for that container's creation.

When enabled for a container, it runs a lightweight desktop with TigerVNC,
openbox, and noVNC/websockify. During creation, `relik` generates a random
8-character VNC password (VNC authentication only uses the first eight
characters), publishes container port `6080` on a random port bound to
`127.0.0.1`, and writes the container info file. The URL and password are
printed after creation and are available later with:

```sh
relik info work      # status, NoVNC URL/port/password, logging, resources, mounts
relik vnc work     # print the URL and password (starts the container if stopped)
relik vnc work --open
```

The NoVNC URL looks like
`http://127.0.0.1:49152/vnc.html?autoconnect=true&resize=scale&path=websockify`.
Inside the container, `Xtigervnc` listens only on `127.0.0.1:5901` and
`websockify` bridges container port `6080` to it; Docker only publishes that
port on the host loopback interface. The info file contains the password and is
written with owner-only permissions. Containers created without NoVNC sleep
until entered and do not publish a desktop port; recreate the container with
`--vnc` if you need the desktop later.

NoVNC requires the relik image entrypoint and the `relik.image=true` image
label. If NoVNC is requested for another image, it is disabled with a warning.
Containers created from other images are started with `/bin/sleep infinity`
instead, and logging requires the image to provide util-linux `script`.

## Session logging

Pass `-l` / `--logging` to `enter` or `start` (or set `logging = true` in the
config) to record the full interactive shell session:

```sh
relik enter work --logging
relik start work --logging
relik enter work --logging=false
```

The container entrypoint always mounts `<data-dir>/<name>/logs` at
`/var/log/relik`. With logging enabled, `relik` runs the shell through
util-linux `script(1)` inside the container:

```text
script -qefac <shell> /var/log/relik/session-YYYYMMDD-HHMMSS.log
```

Because `/var/log/relik` is bind-mounted, the log appears on the host as
`<data-dir>/<name>/logs/session-YYYYMMDD-HHMMSS.log` (a numeric suffix is added
if a file with that name already exists). `relik` prints both the host path
and, when the session ends, confirmation that the log was saved. Log files are
kept when a container is removed.

Passing `--logging` or `--logging=false` to `start` or `enter` persists the
choice for that container in its info file; `start` on an existing container
does not change the default unless the flag is passed. Containers created
before logging support (or from custom images) may lack the `/var/log/relik`
mount; `relik` warns and runs the shell without logging in that case, so
recreate the container to enable it.

## Firefox ESR

The image installs Firefox ESR with enterprise policies at
`/etc/firefox-esr/policies/policies.json` (also copied from the distribution
policy directory). Telemetry, studies, Pocket, and Mozilla recommendations are
disabled, the bookmarks toolbar is always shown, and managed bookmarks provide
a curated set of penetration-testing references and tools (HackTricks, The
Hacker Recipes, PayloadsAllTheThings, GTFOBins, LOLBAS, PortSwigger Web
Security Academy, SecLists, Kali Tools, Exploit-DB, MITRE ATT&CK, OWASP WSTG,
CyberChef, revshells, Regex101, local resources, Hack The Box, TryHackMe, Root
Me, and CTFtime).

The following extensions are downloaded at image build time from
addons.mozilla.org, verified with pinned SHA-256 checksums, and installed via
`ExtensionSettings`:

- FoxyProxy Standard (pinned to the navbar)
- User-Agent Switcher
- Cookie-Editor (pinned to the navbar)
- Multi-Account Containers
- DotGit
- JSONView
- Retire.js
- HackBar

Extensions keep their own licenses. Their notices and full license texts are
installed in `/usr/share/doc/relik/CONTAINER-NOTICES` and
`/usr/share/doc/relik/licenses/`. Wappalyzer, Multi URL Opener, and Caido are
not included because their add-on listings specify `All Rights Reserved`.

Launch Firefox ESR from a container shell with `firefox-esr` (or from the
desktop). Policies apply to the default profile created on first launch.

## Shell, Atuin, and the command cheatsheet

The default zsh configuration (`image/zshrc`) is installed for `root` and in
`/etc/skel/.zshrc` for new users. It includes:

- History settings with a large history and shared/append behavior.
- Aliases: `reload="source $HOME/.zshrc"`, `ll="ls -lh --color=auto"`,
  `la="ls -lah --color=auto"`, `ars="arsenal-ng"`, and `lb="lootbox"`.
- A two-line Kali/Parrot-style prompt. The first line shows the current time
  with timezone `HH:MM:SS TZ`, user/host, current directory, and git
  branch/status; the second line has a `└─` turn-in and the status-colored
  prompt character only.
- `/opt/relik/resources` prepended to `PATH`.
- Atuin shell integration, configured with `auto_sync = false` and
  `update_check = false` for offline/CTF use. Up arrow opens the Atuin history
  search; Ctrl-P recalls the previous command directly with zsh's own history
  widget at the standard prompt.
- Ctrl-[ acts as Escape on the command line, cancelling the current input
  while preserving Meta/Alt key sequences.

During the image build, the built-in pentest command cheatsheet
(`image/pentest-history`) is installed as `/root/.zsh_history` and imported
into Atuin with `atuin import zsh`. The imported Atuin database and history are
also copied into `/etc/skel` so newly created users get the cheatsheet history.

## Lootbox (pentest environment and loot store)

The image includes `lootbox`, a small local JSON store and environment manager
for variables used by the preloaded Atuin command cheatsheet. Instead of
manually running `export LB_TARGET=10.10.10.10` and trying to remember
previously found hosts, domains, and credentials, add them to lootbox and
switch the active value when needed. Lootbox exports namespaced variables
(`LB_TARGET`, `LB_DOMAIN`, `LB_USER`, `LB_PASS`) so they do not clash with
standard shell variables or other tools; `LHOST` and `LPORT` are also managed.

State is stored at `~/.local/share/lootbox/lootbox.json` (mode `0600`), and a
generated shell environment file is written to
`~/.local/share/lootbox/env.sh`. Both `LOOTBOX_STATE` and `LOOTBOX_ENV_FILE`
can override those paths.

The default zsh configuration defines a `lootbox` shell function that runs
the command and then reloads the active values into the current shell, so
changes take effect immediately:

```sh
# Targets: $LB_TARGET
lootbox target add 10.10.10.10 --note 'initial host'
lootbox target add 10.10.10.25 --note 'pivot target'
lootbox target list
lootbox target use 2                 # $LB_TARGET is now 10.10.10.25
lootbox target note 2 'domain controller'

# Domains: $LB_DOMAIN
lootbox domain add corp.local --note 'main AD domain'
lootbox domain use 1

# Credentials: $LB_USER and $LB_PASS
lootbox cred add alice --password 'Password123!' --note 'found in share'
lootbox cred add guest --password '' --note 'anonymous login'
lootbox cred list
lootbox cred use 2                   # $LB_USER/$LB_PASS switch together

# Listener settings: $LHOST and $LPORT
lootbox lhost set 10.10.14.20
lootbox lport set 4444

# Open the TUI (lootbox with no arguments also starts the TUI)
lootbox tui
lootbox
lb                                        # zsh alias for lootbox

# Show current values or print the shell script
lootbox status
lootbox env
```

The first entry added to a category becomes active automatically unless an
active entry already exists. Use `--active` on `add` to switch immediately.
`note` updates a note, `rm` deletes an entry (clearing it if active), and
`unset` clears the active selection while keeping the stored entries. Use
`lootbox target|domain|cred list` to browse entries with `*` marking the active
one. Empty passwords are supported.

`lootbox tui` opens a light curses interface for browsing all entries:

- Up/Down or `j`/`k` move between entries.
- Enter selects an entry as active; on `LHOST`/`LPORT` it edits the value.
- `a` adds a target, domain, or credential (with optional note).
- `e` edits the note for the selected entry.
- `x` deletes the selected entry (or clears the selected setting).
- `u` clears the active selection for the selected category or setting.
- `q` quits.

Because the generated environment is loaded at shell startup and refreshed
after each `lootbox` command, active values persist across shells and container
restarts. Manual `export LB_TARGET=...` overrides still work normally for ad-hoc
use; running `lootbox` commands updates the managed variables again. To apply
stored values manually in another shell, run `eval "$(lootbox env)"`.

## Default image

The Dockerfile lives in [`image/Dockerfile`](image/Dockerfile). It is based on
`kalilinux/kali-rolling` and installs:

- `kali-linux-headless`, `tmux`, `neovim`, `atuin`, `iputils-ping`,
  `arsenal-ng`, `tealdeer`, `htop`, `openvpn`, `python3`, `tzdata`, `zsh`,
  `curl`, `ca-certificates`, and `jq`
- `firefox-esr`
- `tigervnc-standalone-server`, `tigervnc-tools`, `novnc`, `websockify`,
  `openbox`, `xterm`, `dbus-x11`, `fonts-dejavu-core`, `xfonts-base`, and
  `x11-xserver-utils`

During the image build:

- An Openbox desktop menu (`image/openbox-menu.xml`) with Firefox ESR and
  terminal launchers is installed at `/etc/xdg/openbox/menu.xml`.
- `zsh` is set as the default shell for `root` (and the default for new users),
  with `image/zshrc` installed in `/root/.zshrc` and `/etc/skel/.zshrc`.
- Atuin's config (`image/atuin-config.toml`) is installed for root and in
  `/etc/skel/.config/atuin/config.toml`; the built-in command cheatsheet
  (`image/pentest-history`) is imported into Atuin and `atuin init zsh` is
  validated.
- Firefox ESR policies (`image/firefox-policies.json`) are installed and
  pinned extensions are downloaded and checksum-verified.
- `/usr/local/bin/relik-start` is installed as the container entrypoint; it
  starts Xtigervnc, openbox, and websockify for NoVNC or sleeps when NoVNC is
  disabled.
- `/usr/local/bin/lootbox` is installed for managing pentest environment
  variables and stored loot.
- `tldr --update` pre-populates the tealdeer page cache.
- Project license/notices are installed at `/usr/share/doc/relik/` along with a
  package manifest and preserved package copyright files; third-party notices
  are at `/usr/share/doc/relik/CONTAINER-NOTICES`.

Building the image requires network access for apt, the Firefox extensions, and
`tldr --update`.

## Development

```sh
make build     # build ./relik for the current platform
make test      # run Go and lootbox tests
make vet       # run go vet
make notices   # regenerate THIRD_PARTY_NOTICES from Go dependencies
make cross     # cross-compile Linux/macOS/Windows amd64 and arm64 into dist/
make image     # build the container image locally
```

### Releases

- Pushing a tag like `v1.0.0` runs GoReleaser via
  `.github/workflows/release.yml`, attaching compiled archives and
  `checksums.txt` for Linux, macOS, and Windows (`amd64`/`arm64`) to the GitHub
  release.
- `.github/workflows/docker.yml` builds and publishes the container image to
  `ghcr.io/parallaxnorth/relik` on pushes to `main` that touch `image/`, on
  version tags, on manual dispatch, and on a weekly schedule to pick up Kali
  rolling updates.
- `.github/workflows/ci.yml` checks formatting, vets, tests, and verifies all
  cross-compile targets.

## Responsible use

relik is intended for authorized security testing, lab work, and education.
You are responsible for complying with all applicable laws and obtaining
permission before testing systems you do not own. The software is provided
“as is”, without warranty of any kind, as described in the license.

## License

relik is licensed under the [Apache License, Version 2.0](LICENSE).
Copyright 2026 ParallaxNorth. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE)
for the project license and attribution, and
[`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES) for the Go dependency and Go
runtime notices bundled in release archives.

The container image includes third-party Kali Linux packages, Firefox ESR,
Firefox extensions, and tldr-pages content under their own licenses. Their
notices are in [`image/CONTAINER-NOTICES`](image/CONTAINER-NOTICES) and
installed in the image under `/usr/share/doc/relik/` with full license texts in
`/usr/share/doc/relik/licenses/`; package copyright files are preserved under
`/usr/share/doc/<package>/copyright` and installed package versions are listed
in `/usr/share/doc/relik/package-manifest.txt`.

Release archives include `LICENSE`, `NOTICE`, and `THIRD_PARTY_NOTICES`.
Regenerate `THIRD_PARTY_NOTICES` with `make notices` after changing Go
dependencies.

Project layout:

```text
main.go                     CLI entry point
internal/cli/               Cobra commands, config wiring, info/logging logic
internal/config/            TOML config load/save/validation and first-run wizard
internal/docker/            Docker CLI wrapper and argument construction
internal/relik/           Names, mounts, info file, paths, secrets, formatting
internal/ui/                Lipgloss colored output
internal/buildinfo/         Version/build metadata injected via ldflags
image/                      Dockerfile, entrypoint, zshrc, Atuin config, Firefox policy, history
```
