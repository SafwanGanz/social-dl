package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const maxDownloadBytes = int64(2 << 30)

type downloadRequest struct {
	URL    string `json:"url"`
	Format string `json:"format"` // video or audio
}

func main() {
	key := strings.TrimSpace(os.Getenv("SOCIAL_DL_API_KEY"))
	if key == "" {
		log.Fatal("SOCIAL_DL_API_KEY is required")
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("POST /download", auth(key, http.HandlerFunc(downloadHandler)))
	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("social-dl listening on :%s", port)
	log.Fatal(server.ListenAndServe())
}

func auth(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func downloadHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req downloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if !allowedURL(req.URL) {
		http.Error(w, "only public YouTube and Instagram URLs are supported", http.StatusBadRequest)
		return
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "video" && format != "audio" {
		http.Error(w, "format must be video or audio", http.StatusBadRequest)
		return
	}

	tmp, err := os.MkdirTemp("", "social-dl-")
	if err != nil {
		http.Error(w, "download unavailable", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmp)
	output := filepath.Join(tmp, "media.%(ext)s")
	args := []string{"--no-playlist", "--playlist-items", "1", "--no-warnings", "--max-filesize", "2G", "--socket-timeout", "20", "-o", output}
	if format == "audio" {
		args = append(args, "-f", "bestaudio/best", "--extract-audio", "--audio-format", "mp3")
	} else {
		args = append(args, "-f", "best[height<=720][vcodec!=none][acodec!=none]/bestvideo[height<=720][vcodec!=none]+bestaudio[acodec!=none]/best[height<=720][vcodec!=none]", "--merge-output-format", "mp4")
	}
	if providerHome := strings.TrimSpace(os.Getenv("BGUTIL_POT_HOME")); providerHome != "" {
		args = append(args, "--extractor-args", "youtubepot-bgutilscript:server_home="+providerHome)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
	defer cancel()
	runDownload := func(playerClient string) ([]byte, error) {
		attemptArgs := append([]string(nil), args...)
		if playerClient != "" {
			attemptArgs = append(attemptArgs, "--extractor-args", "youtube:player_client="+playerClient)
		}
		attemptArgs = append(attemptArgs, req.URL)
		return exec.CommandContext(ctx, "yt-dlp", attemptArgs...).CombinedOutput()
	}
	outputBytes, err := runDownload("")
	if err != nil && isYouTubeURL(req.URL) && isYouTubeBotCheckError(string(outputBytes)) {
		for _, playerClient := range []string{"android_vr,tv_embedded", "mweb,web_embedded,ios"} {
			if ctx.Err() != nil {
				break
			}
			log.Printf("yt-dlp retrying with YouTube player client profile %q", playerClient)
			outputBytes, err = runDownload(playerClient)
			if err == nil {
				break
			}
		}
	}
	if err != nil {
		log.Printf("yt-dlp failed: %v (%s)", err, trim(string(outputBytes), 500))
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			http.Error(w, "download timed out", http.StatusGatewayTimeout)
		} else {
			http.Error(w, "download failed", http.StatusUnprocessableEntity)
		}
		return
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) == 0 {
		http.Error(w, "download produced no file", http.StatusUnprocessableEntity)
		return
	}
	path := filepath.Join(tmp, entries[0].Name())
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, "download unavailable", http.StatusInternalServerError)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > maxDownloadBytes {
		http.Error(w, "download exceeds the 2 GiB limit", http.StatusRequestEntityTooLarge)
		return
	}
	contentType := "video/mp4"
	if format == "audio" {
		contentType = "audio/mpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", fmt.Sprint(info.Size()))
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.CopyN(w, file, info.Size())
}

func isYouTubeURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for _, base := range []string{"youtube.com", "youtube-nocookie.com", "youtu.be"} {
		if host == base || strings.HasSuffix(host, "."+base) {
			return true
		}
	}
	return false
}

func isYouTubeBotCheckError(output string) bool {
	output = strings.ToLower(output)
	return strings.Contains(output, "confirm you're not a bot") ||
		strings.Contains(output, "confirm you’re not a bot") ||
		strings.Contains(output, "sign in to confirm")
}

func allowedURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for _, base := range []string{"youtube.com", "youtube-nocookie.com", "youtu.be", "instagram.com", "instagr.am"} {
		if host == base || strings.HasSuffix(host, "."+base) {
			return true
		}
	}
	return false
}

func trim(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max]
	}
	return s
}
