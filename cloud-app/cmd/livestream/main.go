package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"kicau.cloud/control/internal/livestream"
)

func main() {
	configPath := flag.String("config", "/config/cameras.json", "ordered camera catalog")
	apiURL := flag.String("media-api", "http://kicau_mediamtx:9997", "MediaMTX control API")
	hlsURL := flag.String("media-hls", "http://kicau_mediamtx:8888", "MediaMTX HLS origin")
	snapshotDir := flag.String("snapshots", "/snapshots", "persistent snapshot directory")
	listen := flag.String("listen", ":8092", "HTTP listen address")
	flag.Parse()

	config, err := os.ReadFile(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	var cameras []livestream.Camera
	if err := json.Unmarshal(config, &cameras); err != nil || cameras == nil {
		log.Fatal("cameras.json must contain an ordered array of cameras")
	}
	catalog, err := livestream.New(cameras, *apiURL, *hlsURL, *snapshotDir)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/public/livestreams", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		err := json.NewEncoder(w).Encode(struct {
			Success bool                `json:"success"`
			Data    []livestream.Stream `json:"data"`
		}{true, catalog.Streams()})
		if err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("GET /live/snapshots/{filename}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutSuffix(r.PathValue("filename"), ".jpg")
		if !ok {
			http.NotFound(w, r)
			return
		}
		file, err := catalog.OpenSnapshot(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.Error(w, "Snapshot unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "public, no-cache")
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	})
	server := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		catalog.Run(ctx)
	}()
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			log.Print(err)
		}
	}()
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-done
}
