package livestream

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Camera struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Stream struct {
	Camera
	IsLive      bool   `json:"is_live"`
	StreamURL   string `json:"stream_url,omitempty"`
	SnapshotURL string `json:"snapshot_url,omitempty"`
}

type Catalog struct {
	cameras     []Camera
	byID        map[string]Camera
	apiURL      string
	hlsURL      string
	snapshotDir string
	client      *http.Client
	mu          sync.RWMutex
	ready       map[string]bool
}

var cameraID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")

func New(cameras []Camera, apiURL, hlsURL, snapshotDir string) (*Catalog, error) {
	catalog := &Catalog{
		cameras: cameras, byID: make(map[string]Camera), apiURL: apiURL,
		hlsURL: hlsURL, snapshotDir: snapshotDir, client: &http.Client{Timeout: 4 * time.Second},
	}
	for _, camera := range cameras {
		if !cameraID.MatchString(camera.ID) || strings.TrimSpace(camera.Name) == "" || catalog.byID[camera.ID].ID != "" {
			return nil, fmt.Errorf("invalid or duplicate camera %q", camera.ID)
		}
		catalog.byID[camera.ID] = camera
	}
	if err := os.MkdirAll(snapshotDir, 0755); err != nil {
		return nil, err
	}
	return catalog, nil
}

func (c *Catalog) Run(ctx context.Context) {
	var workers sync.WaitGroup
	defer workers.Wait()
	for _, camera := range c.cameras {
		workers.Go(func() {
			timer := time.NewTimer(0)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					delay := 5 * time.Second
					if c.isLive(camera.ID) {
						next := time.Now().Add(30 * time.Second)
						if err := c.capture(ctx, camera.ID); err != nil && ctx.Err() == nil {
							log.Printf("snapshot %s: %v", camera.ID, err)
						}
						delay = time.Until(next)
					}
					timer.Reset(delay)
				}
			}
		})
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		ready, err := c.readReady(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("MediaMTX status: %v", err)
		}
		c.mu.Lock()
		c.ready = ready
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Catalog) readReady(ctx context.Context) (map[string]bool, error) {
	ready := make(map[string]bool)
	for _, camera := range c.cameras {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiURL+"/v3/paths/get/"+camera.ID, nil)
		if err != nil {
			return ready, err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return ready, err
		}
		var path struct {
			Ready bool `json:"ready"`
		}
		status := resp.StatusCode
		if status == http.StatusOK {
			err = json.NewDecoder(resp.Body).Decode(&path)
		}
		resp.Body.Close()
		if err != nil {
			return ready, err
		}
		if status != http.StatusOK && status != http.StatusNotFound {
			return ready, fmt.Errorf("path status: HTTP %d", status)
		}
		ready[camera.ID] = path.Ready
	}
	return ready, nil
}

func (c *Catalog) isLive(id string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready[id]
}

func (c *Catalog) snapshotPath(id string) string {
	return filepath.Join(c.snapshotDir, id+".jpg")
}

func (c *Catalog) capture(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	temp, err := os.CreateTemp(c.snapshotDir, id+"-*.jpg")
	if err != nil {
		return err
	}
	temp.Close()
	defer os.Remove(temp.Name())

	err = exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-threads", "1", "-i", c.hlsURL+"/"+id+"/index.m3u8", "-an", "-frames:v", "1",
		"-vf", "scale=640:-2", "-filter_threads", "1", "-threads", "1", "-q:v", "4", "-y", temp.Name()).Run()
	if err != nil {
		return err
	}
	info, err := os.Stat(temp.Name())
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("FFmpeg produced an empty JPEG")
	}
	return os.Rename(temp.Name(), c.snapshotPath(id))
}

func (c *Catalog) Streams() []Stream {
	c.mu.RLock()
	defer c.mu.RUnlock()
	streams := make([]Stream, 0, len(c.cameras))
	for _, camera := range c.cameras {
		stream := Stream{Camera: camera, IsLive: c.ready[camera.ID]}
		if stream.IsLive {
			stream.StreamURL = "/live/" + camera.ID + "/index.m3u8"
		}
		if info, err := os.Stat(c.snapshotPath(camera.ID)); err == nil {
			stream.SnapshotURL = "/live/snapshots/" + camera.ID + ".jpg?v=" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
		}
		streams = append(streams, stream)
	}
	return streams
}

func (c *Catalog) OpenSnapshot(id string) (*os.File, error) {
	if _, ok := c.byID[id]; !ok {
		return nil, os.ErrNotExist
	}
	return os.Open(c.snapshotPath(id))
}
