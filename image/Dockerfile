# syntax=docker/dockerfile:1
FROM kalilinux/kali-rolling

ENV DEBIAN_FRONTEND=noninteractive \
    LANG=C.UTF-8 \
    LC_ALL=C.UTF-8 \
    SHELL=/usr/bin/zsh \
    TERM=xterm-256color \
    GLYCIN_DISABLE_SANDBOX=i-know-the-risks

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      kali-linux-headless \
      tmux \
      neovim \
      ripgrep \
      iputils-ping \
      arsenal-ng \
      tealdeer \
      htop \
      openvpn \
      python3 \
      tzdata \
      zsh \
      sudo \
      curl \
      ca-certificates \
      jq \
      firefox-esr \
      tigervnc-standalone-server \
      tigervnc-tools \
      novnc \
      websockify \
      xfce4-session \
      xfwm4 \
      xfce4-panel \
      xfdesktop4 \
      xfce4-settings \
      xfconf \
      xfce4-appfinder \
      xfce4-terminal \
      thunar \
      xterm \
      adwaita-icon-theme \
      hicolor-icon-theme \
      dbus-x11 \
      fonts-dejavu-core \
      xfonts-base \
      x11-xserver-utils \
      xclip \
 && apt-get clean \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p \
      /root/.config/atuin \
      /etc/skel/.config/atuin \
      /etc/firefox-esr/policies \
      /usr/lib/firefox-esr/distribution \
      /opt/firefox/extensions \
      /opt/relik/resources \
      /usr/share/doc/relik/licenses \
      /tmp/.X11-unix \
 && chmod 1777 /tmp/.X11-unix

# Atuin is no longer available in Kali rolling's apt repositories. Install a
# pinned static musl release binary and verify its SHA-256 checksum.
ARG ATUIN_VERSION=18.29.0
RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    case "$arch" in \
      amd64) \
        asset="atuin-x86_64-unknown-linux-musl.tar.gz"; \
        sha256="69b19c4b4eed11dcea413d1b43364cb0b31b649b9fc82ebd16d55b1f7e03eb74" \
        ;; \
      arm64) \
        asset="atuin-aarch64-unknown-linux-musl.tar.gz"; \
        sha256="1bd68ef35b39188d004664b5a66227f7fe2c73b599fdf5b4dfca0589fccd7b3c" \
        ;; \
      *) \
        echo "unsupported architecture: $arch" >&2; \
        exit 1 \
        ;; \
    esac; \
    archive="/tmp/atuin.tar.gz"; \
    curl -fsSL --retry 3 -o "$archive" \
      "https://github.com/atuinsh/atuin/releases/download/v${ATUIN_VERSION}/${asset}"; \
    echo "${sha256}  ${archive}" | sha256sum -c -; \
    extract_dir="$(mktemp -d)"; \
    tar -xzf "$archive" -C "$extract_dir"; \
    install -m 0755 "$extract_dir"/*/atuin /usr/local/bin/atuin; \
    /usr/local/bin/atuin --version; \
    rm -rf "$archive" "$extract_dir"

# Install the standalone lootbox application from a pinned release archive
# and verify its SHA-256 checksum.
ARG LOOTBOX_VERSION=0.2.0
RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    case "$arch" in \
      amd64) \
        asset="lootbox_${LOOTBOX_VERSION}_linux_amd64.tar.gz"; \
        sha256="51e0f83865bb6e45ae5d9427a60fd3808a97da350f5986da2a3d507cfd4fde82" \
        ;; \
      arm64) \
        asset="lootbox_${LOOTBOX_VERSION}_linux_arm64.tar.gz"; \
        sha256="8942ab51b005fe74e96b3acb94f4f27d9cf818742940f7def463efc9559cd89b" \
        ;; \
      *) \
        echo "unsupported architecture: $arch" >&2; \
        exit 1 \
        ;; \
    esac; \
    archive="/tmp/lootbox.tar.gz"; \
    curl -fsSL --retry 3 -o "$archive" \
      "https://github.com/ParallaxNorth/lootbox/releases/download/v${LOOTBOX_VERSION}/${asset}"; \
    echo "${sha256}  ${archive}" | sha256sum -c -; \
    extract_dir="$(mktemp -d)"; \
    tar -xzf "$archive" -C "$extract_dir"; \
    install -m 0755 "$extract_dir/lootbox" /usr/local/bin/lootbox; \
    /usr/local/bin/lootbox --version; \
    rm -rf "$archive" "$extract_dir"

COPY image/zshrc /root/.zshrc
COPY image/tmux.conf /etc/tmux.conf
COPY image/atuin-config.toml /root/.config/atuin/config.toml
COPY image/pentest-history /root/.zsh_history
COPY image/relik-start /usr/local/bin/relik-start
COPY image/relik-xfce-session /usr/local/bin/relik-xfce-session
COPY image/xclip /usr/local/bin/xclip
COPY image/firefox-policies.json /usr/lib/firefox-esr/distribution/policies.json
COPY image/xfce4-panel.xml /etc/xdg/xfce4/xfconf/xfce-perchannel-xml/xfce4-panel.xml
COPY image/xfce4-session.xml /etc/xdg/xfce4/xfconf/xfce-perchannel-xml/xfce4-session.xml
COPY image/chromium.d/ /etc/chromium.d/
COPY LICENSE NOTICE THIRD_PARTY_NOTICES image/CONTAINER-NOTICES /usr/share/doc/relik/
COPY image/licenses/ /usr/share/doc/relik/licenses/

# Download pinned Firefox extensions and verify their checksums.
RUN set -eux; \
    cd /opt/firefox/extensions; \
    curl -fsSL --retry 3 -o foxyproxy_standard-9.10.xpi \
      https://addons.mozilla.org/firefox/downloads/file/5384785/foxyproxy_standard-9.10.xpi; \
    curl -fsSL --retry 3 -o uaswitcher-1.4.117.xpi \
      https://addons.mozilla.org/firefox/downloads/file/5330058/uaswitcher-1.4.117.xpi; \
    curl -fsSL --retry 3 -o cookie_editor-1.13.0.xpi \
      https://addons.mozilla.org/firefox/downloads/file/4241002/cookie_editor-1.13.0.xpi; \
    curl -fsSL --retry 3 -o multi_account_containers-8.4.1.xpi \
      https://addons.mozilla.org/firefox/downloads/file/5272233/multi_account_containers-8.4.1.xpi; \
    curl -fsSL --retry 3 -o dotgit-6.0.xpi \
      https://addons.mozilla.org/firefox/downloads/file/5145848/dotgit-6.0.xpi; \
    curl -fsSL --retry 3 -o jsonview-3.2.0.xpi \
      https://addons.mozilla.org/firefox/downloads/file/4494774/jsonview-3.2.0.xpi; \
    curl -fsSL --retry 3 -o retire_js-3.1.1.xpi \
      https://addons.mozilla.org/firefox/downloads/file/5201288/retire_js-3.1.1.xpi; \
    curl -fsSL --retry 3 -o hackbar-1.0.1.xpi \
      https://addons.mozilla.org/firefox/downloads/file/3982563/hackbar-1.0.1.xpi; \
    echo 'be3822abe7f201dfe7243b4265a2fea13205f5b6b9d56e9b1cb2b2d4e463cb5c  foxyproxy_standard-9.10.xpi' > SHA256SUMS; \
    echo 'c6c30cbc4b60c7588e362245c429a39552c31118dcc2c78e62be876de2c842f7  uaswitcher-1.4.117.xpi' >> SHA256SUMS; \
    echo '3d6fd83a8343dfa5e4461d83c2856264fb74b36b1c165305168d013f4831dbb0  cookie_editor-1.13.0.xpi' >> SHA256SUMS; \
    echo '095d9d470158c2c09638b460dee0fca4489b9e47f512ea168d9498f964c79b64  multi_account_containers-8.4.1.xpi' >> SHA256SUMS; \
    echo '64a608f55b56b4a05e77a73d2d17312b4835e3a616950e12aa755e7bed0ef069  dotgit-6.0.xpi' >> SHA256SUMS; \
    echo '0fffb4e08e5e16e8fd598c14fd72a777711dc941be54df80317c754742ca9942  jsonview-3.2.0.xpi' >> SHA256SUMS; \
    echo '6319403489872a329757017add9ddaabc0e66b1dcb8583e45fc620d940856dcd  retire_js-3.1.1.xpi' >> SHA256SUMS; \
    echo '8c1a8ab5dbb8955a2423e10ce019686c2f5a55569f88a35c9eb21227ec8cea35  hackbar-1.0.1.xpi' >> SHA256SUMS; \
    sha256sum -c SHA256SUMS; \
    chmod 644 /opt/firefox/extensions/*.xpi

# Set zsh as the default shell, install configs for future users in /etc/skel,
# import the pentest command cheatsheet into Atuin, and validate the setup.
RUN set -eux; \
    cp /usr/lib/firefox-esr/distribution/policies.json /etc/firefox-esr/policies/policies.json; \
    chmod 755 /usr/local/bin/relik-start /usr/local/bin/relik-xfce-session \
      /usr/local/bin/xclip /usr/local/bin/lootbox; \
    bash -n /usr/local/bin/relik-start; \
    bash -n /usr/local/bin/relik-xfce-session; \
    bash -n /usr/local/bin/xclip; \
    sh -n /etc/chromium.d/relik; \
    tmux -L relik-build-check -f /etc/tmux.conf new-session -d -s check; \
    tmux -L relik-build-check show-options -gv set-clipboard | grep -qx on; \
    tmux -L relik-build-check kill-server; \
    /usr/local/bin/lootbox --version >/dev/null; \
    dpkg-query -W -f='${binary:Package}\t${Version}\t${source:Package}\t${source:Version}\n' \
      > /usr/share/doc/relik/package-manifest.txt; \
    chmod 644 /usr/share/doc/relik/LICENSE /usr/share/doc/relik/NOTICE \
      /usr/share/doc/relik/THIRD_PARTY_NOTICES /usr/share/doc/relik/CONTAINER-NOTICES \
      /usr/share/doc/relik/package-manifest.txt /usr/share/doc/relik/licenses/*; \
    chmod 755 /usr/share/doc/relik /usr/share/doc/relik/licenses; \
    chmod 600 /root/.zsh_history; \
    HOME=/root atuin import zsh; \
    cp -a /root/.atuin /etc/skel/.atuin; \
    cp /root/.zsh_history /etc/skel/.zsh_history; \
    cp /root/.zshrc /etc/skel/.zshrc; \
    cp /etc/tmux.conf /root/.tmux.conf; \
    cp /etc/tmux.conf /etc/skel/.tmux.conf; \
    cp /root/.config/atuin/config.toml /etc/skel/.config/atuin/config.toml; \
    chmod 644 /root/.zshrc /etc/skel/.zshrc \
      /root/.tmux.conf /etc/skel/.tmux.conf /etc/tmux.conf \
      /root/.config/atuin/config.toml /etc/skel/.config/atuin/config.toml; \
    chmod 600 /root/.zsh_history /etc/skel/.zsh_history; \
    usermod -s /usr/bin/zsh root; \
    useradd -D -s /usr/bin/zsh; \
    useradd -m -U -s /usr/bin/zsh -c 'relik user' relik; \
    passwd -d relik >/dev/null; \
    usermod -aG sudo relik; \
    printf '%s\n' 'relik ALL=(ALL:ALL) NOPASSWD: ALL' > /etc/sudoers.d/relik; \
    chmod 0440 /etc/sudoers.d/relik; \
    visudo -cf /etc/sudoers.d/relik >/dev/null; \
    cp -a /etc/skel/. /home/relik/; \
    chown -R relik:relik /home/relik; \
    zsh -n /root/.zshrc; \
    atuin init zsh >/dev/null

# Pre-populate the tealdeer (tldr) page cache.
RUN tldr --update

ENV HOME=/home/relik

WORKDIR /home/relik

USER relik

EXPOSE 6080

LABEL org.opencontainers.image.title="relik" \
      org.opencontainers.image.description="Kali Linux container image for relik with NoVNC desktop, Firefox ESR, zsh, tmux, neovim, Atuin, and common security tools" \
      org.opencontainers.image.source="https://github.com/ParallaxNorth/relik" \
      org.opencontainers.image.licenses="Apache-2.0" \
      relik.image="true"

ENTRYPOINT ["/usr/local/bin/relik-start"]
