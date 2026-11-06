# icedot sandbox: where bots run commands and skill scripts.
# Build: docker build -t icedot-sandbox:3 server/sandbox
FROM python:3.12-slim-bookworm

ENV DEBIAN_FRONTEND=noninteractive PYTHONDONTWRITEBYTECODE=1 PIP_NO_CACHE_DIR=1 LANG=C.UTF-8

# Optional mirrors, e.g.
#   --build-arg APT_MIRROR=mirrors.ustc.edu.cn --build-arg PIP_INDEX=https://mirrors.aliyun.com/pypi/simple
ARG APT_MIRROR=""
ARG PIP_INDEX=""
#   --build-arg NODE_MIRROR=https://npmmirror.com/mirrors/node --build-arg NPM_REGISTRY=https://registry.npmmirror.com
ARG NODE_MIRROR="https://nodejs.org/dist"
ARG NPM_REGISTRY=""
RUN if [ -n "$APT_MIRROR" ]; then sed -i "s|deb.debian.org|$APT_MIRROR|g" /etc/apt/sources.list.d/debian.sources; fi

RUN printf 'Acquire::Retries "8";\nAcquire::http::Timeout "60";\n' > /etc/apt/apt.conf.d/80retries

# Native libraries WeasyPrint needs (Pango/HarfBuzz), PDF tools, and
# LibreOffice (headless) to convert/render Office files. Separate layers so a
# flaky download only redoes its own step.
RUN apt-get update && apt-get install -y --no-install-recommends \
        libpango-1.0-0 libpangoft2-1.0-0 libharfbuzz-subset0 \
        poppler-utils fontconfig fonts-dejavu-core curl jq zip unzip \
    && rm -rf /var/lib/apt/lists/*
RUN apt-get update && apt-get install -y --no-install-recommends \
        libreoffice-impress libreoffice-writer libreoffice-calc \
    && rm -rf /var/lib/apt/lists/*
# CJK + emoji fonts (large download).
RUN apt-get update && apt-get install -y --no-install-recommends \
        fonts-noto-cjk fonts-noto-color-emoji \
    && rm -rf /var/lib/apt/lists/* && fc-cache -f

# Document toolchain used by the built-in skills (and free for bots to use).
RUN pip install ${PIP_INDEX:+-i $PIP_INDEX} \
        weasyprint==63.1 pydyf==0.11.0 markdown==3.7 pygments==2.18.0 \
        python-pptx==1.0.2 python-docx==1.1.2 openpyxl==3.1.5 \
        matplotlib==3.9.2 pandas==2.2.3 pillow==11.0.0 pypdf==5.1.0

# Unprivileged user; /workspace is the bot's workspace (bind-mounted).
RUN useradd -m -u 1000 bot && mkdir -p /workspace && chown bot /workspace
# matplotlib only reads the first face of a .ttc (Noto Sans CJK JP), so pull
# the Simplified Chinese faces out as standalone fonts.
RUN python -c 'from fontTools.ttLib import TTCollection as C; [f.save("/usr/local/share/fonts/NotoSansCJKsc-%s.otf" % w) for w in ("Regular", "Bold") for f in C("/usr/share/fonts/opentype/noto/NotoSansCJK-%s.ttc" % w).fonts if f["name"].getDebugName(1) == "Noto Sans CJK SC"]' \
    && ls /usr/local/share/fonts/NotoSansCJKsc-Regular.otf && fc-cache -f
# /home/bot is a tmpfs at run time, so system-wide config lives in /etc.
RUN printf 'font.family: sans-serif\nfont.sans-serif: Noto Sans CJK SC, DejaVu Sans\naxes.unicode_minus: False\n' > /etc/matplotlibrc
ENV MATPLOTLIBRC=/etc/matplotlibrc MPLCONFIGDIR=/tmp/matplotlib
# git for fetching code/skills (through the egress proxy).
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates \
    && rm -rf /var/lib/apt/lists/*
# Everyday dev tools: compilers, search, media, document conversion.
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential pkg-config libatomic1 xz-utils file less \
        ripgrep fd-find tree sqlite3 pandoc \
    && ln -s /usr/bin/fdfind /usr/local/bin/fd \
    && rm -rf /var/lib/apt/lists/*
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg imagemagick \
    && rm -rf /var/lib/apt/lists/*
# Node.js LTS with npm, pnpm and yarn.
ARG NODE_VERSION=22.23.4
RUN arch=$(dpkg --print-architecture | sed 's/amd64/x64/') \
    && curl -fsSL "$NODE_MIRROR/v$NODE_VERSION/node-v$NODE_VERSION-linux-$arch.tar.xz" \
       | tar -xJ -C /usr/local --strip-components=1 --exclude='*.md' --exclude=LICENSE \
    && npm install -g ${NPM_REGISTRY:+--registry=$NPM_REGISTRY} pnpm@10 yarn@1 \
    && npm cache clean --force && node -v && pnpm -v && yarn -v
# uv (fast Python package/project manager).
RUN pip install ${PIP_INDEX:+-i $PIP_INDEX} uv==0.13.6 && uv --version
# Installs and caches go into the workspace (the root filesystem is read-only
# and /home/bot is a small tmpfs), so they survive between commands.
ENV NPM_CONFIG_PREFIX=/workspace/.npm-global \
    NPM_CONFIG_CACHE=/workspace/.cache/npm \
    NPM_CONFIG_UPDATE_NOTIFIER=false NPM_CONFIG_FUND=false \
    npm_config_store_dir=/workspace/.cache/pnpm-store \
    PNPM_HOME=/workspace/.npm-global/bin \
    YARN_CACHE_FOLDER=/workspace/.cache/yarn \
    UV_CACHE_DIR=/workspace/.cache/uv UV_TOOL_DIR=/workspace/.uv-tools UV_TOOL_BIN_DIR=/workspace/.npm-global/bin \
    UV_LINK_MODE=copy \
    PATH=/workspace/.npm-global/bin:/workspace/.pydeps/bin:/workspace/node_modules/.bin:$PATH
# Commands run under `bash -l`, whose /etc/profile resets PATH.
RUN echo 'export PATH=/workspace/.npm-global/bin:/workspace/.pydeps/bin:/workspace/node_modules/.bin:$PATH' > /etc/profile.d/icedot-path.sh
ENV NPM_CONFIG_REGISTRY=${NPM_REGISTRY:-https://registry.npmjs.org/} \
    YARN_REGISTRY=${NPM_REGISTRY:-https://registry.yarnpkg.com}
# pip installs persist in the workspace (the root filesystem is read-only).
ENV PIP_TARGET=/workspace/.pydeps PYTHONPATH=/workspace/.pydeps PIP_DISABLE_PIP_VERSION_CHECK=1
# The egress proxy runs from this same image (see internal/sandbox).
COPY egress.py /opt/icedot/egress.py
USER bot
WORKDIR /workspace
