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

	cloud := livestream.Cloud{Base: os.Getenv("LIVESTREAM_CLOUD_URL"), Key: os.Getenv("LIVESTREAM_INTERNAL_KEY")}
	var cameras []livestream.Camera
	if cloud.Base == "" {
		config, err := os.ReadFile(*configPath)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(config, &cameras); err != nil || cameras == nil {
			log.Fatal("cameras.json must contain an ordered array of cameras")
		}
	} else if len(cloud.Key) < 32 {
		log.Fatal("LIVESTREAM_INTERNAL_KEY must contain at least 32 characters")
	}
	catalog, err := livestream.New(cameras, *apiURL, *hlsURL, *snapshotDir)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	if cloud.Base != "" {
		catalog.UseCloud(cloud)
		mux.HandleFunc("POST /internal/authorize", catalog.Authorize)
	}
	mux.HandleFunc("GET /api/v1/public/livestreams", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		streams, err := catalog.Streams()
		if err != nil {
			http.Error(w, "Livestream catalog unavailable", http.StatusServiceUnavailable)
			return
		}
		err = json.NewEncoder(w).Encode(struct {
			Success bool                `json:"success"`
			Data    []livestream.Stream `json:"data"`
		}{true, streams})
		if err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("GET /api/v1/public/livestream-programs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		programs, err := catalog.Programs(r.Context())
		if err != nil {
			http.Error(w, "Livestream catalog unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(struct {
			Success bool                 `json:"success"`
			Data    []livestream.Program `json:"data"`
		}{true, programs})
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
