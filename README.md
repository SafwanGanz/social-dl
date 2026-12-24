# social-dl

Standalone Go HTTP service for authorized YouTube and Instagram media downloads. It runs `yt-dlp` in its own Railway service and returns one MP3 or MP4 per request. The Docker image installs the bgutil yt-dlp plugin and its Node script provider for YouTube proof-of-origin token support.

## API

`POST /download` requires `Authorization: Bearer $SOCIAL_DL_API_KEY` and JSON:

```json
{"url":"https://www.youtube.com/watch?v=...","format":"audio"}
```

`format` is `audio` or `video`. The response is the media file. `GET /health` is the Railway health check. Requests are limited to public YouTube and Instagram URLs, single items, and 2 GiB; each download has an eight minute timeout. The token provider may help with YouTube checks, but cannot guarantee access or bypass IP-based login restrictions; cookies may still be needed.

## Railway deployment

Create a separate Railway service from this repository and set its **Root Directory** to `/social-dl`. Add a strong random `SOCIAL_DL_API_KEY` variable, deploy, and copy the generated public service URL. In the bot service set `SOCIAL_DL_API_URL` to that URL and set `SOCIAL_DL_API_KEY` to the same key. The bot uses the service for Instagram and YouTube downloads when the URL is configured; without it, existing local download handling remains available.

For local development, run `go run .` from this folder with `SOCIAL_DL_API_KEY` and `PORT` set.

With Docker, copy `.env.example` to `.env`, replace the placeholder API key, and run:

```sh
docker build -t social-dl .
docker run --env-file .env -p 8080:8080 social-dl
```
