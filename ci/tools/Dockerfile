FROM cgr.dev/chainguard/wolfi-base@sha256:08fde33c72c0d405d41a7176291e445d12572ce9adc8fe494aa0be6e92f826a5
RUN apk add --no-cache bash coreutils curl git gzip jq
ENV CTYL_TOOLS_DIR=/opt/ctyl PATH="/opt/ctyl/bin:${PATH}"
COPY scripts/install-tools.sh scripts/tool-versions.env /opt/ctyl/scripts/
RUN /opt/ctyl/scripts/install-tools.sh && rm -rf /opt/ctyl/dl
CMD ["bash"]
