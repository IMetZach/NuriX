FROM golang:1.26-alpine

RUN apk add --no-cache \
    git \
    bash \
    gcc \
    musl-dev \
    openssh-client \
    zsh \
    wget \
    libstdc++ \
    ca-certificates \
    coreutils \
    flock

# Cursor's remote-server install script uses `base64 -D` (macOS) and `flock -w`.
# BusyBox/GNU base64 only accept -d; BusyBox flock has no -w.
# https://forum.cursor.com/t/cursor-server-stopped-working-because-of-base64-option-d/159260
RUN mkdir -p /usr/local/libexec/cursor-bin \
    && ln -sf "$(readlink -f /bin/base64)" /usr/local/libexec/cursor-bin/base64 \
    && printf '%s\n' \
        '#!/bin/sh' \
        'if [ "$1" = "-D" ]; then shift; exec /usr/local/libexec/cursor-bin/base64 -d "$@"; fi' \
        'exec /usr/local/libexec/cursor-bin/base64 "$@"' \
        > /usr/local/bin/base64 \
    && chmod +x /usr/local/bin/base64 \
    && ln -sf /usr/local/bin/base64 /usr/bin/base64 \
    && ln -sf /usr/local/bin/base64 /bin/base64

RUN adduser -D -h /home/vscode -u 1001 -s /bin/zsh vscode

USER vscode
