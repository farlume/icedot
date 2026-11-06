# icedot sandbox: where bots run commands and skill scripts.
# Build: docker build -t icedot-sandbox:2 server/sandbox
FROM python:3.12-slim-bookworm

ENV DEBIAN_FRONTEND=noninteractive PYTHONDONTWRITEBYTECODE=1 PIP_NO_CACHE_DIR=1 LANG=C.UTF-8

# Optional mirrors, e.g.
#   --build-arg APT_MIRROR=mirrors.ustc.edu.cn --build-arg PIP_INDEX=https://mirrors.aliyun.com/pypi/simple
ARG APT_MIRROR=""
ARG PIP_INDEX=""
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
# pip installs persist in the workspace (the root filesystem is read-only).
ENV PIP_TARGET=/workspace/.pydeps PYTHONPATH=/workspace/.pydeps PIP_DISABLE_PIP_VERSION_CHECK=1
# The egress proxy runs from this same image (see internal/sandbox).
COPY egress.py /opt/icedot/egress.py
USER bot
WORKDIR /workspace
