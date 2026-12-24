FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/social-dl .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates ffmpeg python3 python3-venv \
    build-essential curl gnupg git \
    && curl -fsSL https://deb.nodesource.com/setup_22.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/* \
    && python3 -m venv /opt/venv
ENV PATH="/opt/venv/bin:$PATH"
RUN pip install --no-cache-dir --upgrade pip \
    && pip install --no-cache-dir --prefer-binary "yt-dlp[default,curl-cffi]" bgutil-ytdlp-pot-provider
# Install the matching bgutil script provider used by yt-dlp's plugin.
RUN git clone --single-branch --branch 2.0.2 https://github.com/Brainicism/bgutil-ytdlp-pot-provider.git /opt/bgutil \
    && cd /opt/bgutil/server && npm ci && npx tsc
WORKDIR /app
COPY --from=build /out/social-dl /app/social-dl
ENV BGUTIL_POT_HOME=/opt/bgutil/server
ENV PORT=8080
ENV SOCIAL_DL_API_KEY="sonicos_93c6e4c5b9d23b9579fb73f38492fd3daead0487282b03cc"
EXPOSE 8080
CMD ["/app/social-dl"]
