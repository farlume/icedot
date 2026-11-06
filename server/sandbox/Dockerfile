# icedot sandbox: where bots run commands and skill scripts.
# Build: docker build -t icedot-sandbox:1 server/sandbox
FROM python:3.12-slim-bookworm

ENV DEBIAN_FRONTEND=noninteractive PYTHONDONTWRITEBYTECODE=1 PIP_NO_CACHE_DIR=1 LANG=C.UTF-8

# Optional mirrors, e.g.
#   --build-arg APT_MIRROR=mirrors.aliyun.com --build-arg PIP_INDEX=https://mirrors.aliyun.com/pypi/simple
ARG APT_MIRROR=""
ARG PIP_INDEX=""
RUN if [ -n "$APT_MIRROR" ]; then sed -i "s|deb.debian.org|$APT_MIRROR|g" /etc/apt/sources.list.d/debian.sources; fi

# CJK fonts, the native libraries WeasyPrint needs (Pango/HarfBuzz), and
# LibreOffice (headless) to render Office files to PDF/PNG for checking.
RUN apt-get update && apt-get install -y --no-install-recommends \
        fonts-noto-cjk fonts-noto-color-emoji fonts-dejavu-core \
        libpango-1.0-0 libpangoft2-1.0-0 libharfbuzz-subset0 \
        poppler-utils fontconfig curl jq zip unzip \
        libreoffice-impress libreoffice-writer libreoffice-calc \
    && rm -rf /var/lib/apt/lists/* && fc-cache -f

# Document toolchain used by the built-in skills (and free for bots to use).
RUN pip install ${PIP_INDEX:+-i $PIP_INDEX} \
        weasyprint==63.1 pydyf==0.11.0 markdown==3.7 pygments==2.18.0 \
        python-pptx==1.0.2 python-docx==1.1.2 openpyxl==3.1.5 \
        matplotlib==3.9.2 pandas==2.2.3 pillow==11.0.0 pypdf==5.1.0

# Unprivileged user; /workspace is the bot's workspace (bind-mounted).
RUN useradd -m -u 1000 bot && mkdir -p /workspace && chown bot /workspace
RUN mkdir -p /home/bot/.config/matplotlib && echo "font.sans-serif: Noto Sans CJK SC, DejaVu Sans" > /home/bot/.config/matplotlib/matplotlibrc && chown -R bot /home/bot/.config
USER bot
WORKDIR /workspace
