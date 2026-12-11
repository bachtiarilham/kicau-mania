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

	"kicau.cloud/control/internal/media/model"
)

const (
	PublicStreamsPath  = "/api/v1/media/livestream-cameras"
	PublicProgramsPath = model.LivestreamProgramsPath
	PublicHLSPrefix    = "/live/"
	HLSPlaylistSuffix  = "/index.m3u8"
)

type PublicCatalog[T any] struct {
	Success bool `json:"success"`
	Data    []T  `json:"data"`
}

type Camera struct {
	ArenaID   string `json:"arena_id,omitempty"`
	ArenaName string `json:"arena_name,omitempty"`
	ID        string `json:"id"`
	Name      string `json:"name"`
}

type Stream struct {
	Camera
	IsLive      bool   `json:"is_live"`
	StreamURL   string `json:"stream_url,omitempty"`
	SnapshotURL string `json:"snapshot_url,omitempty"`
}

type Catalog struct {
	cloud       *Cloud
	cameras     []Camera
	byID        map[string]Camera
	apiURL      string
	hlsURL      string
	snapshotDir string
	client      *http.Client
	mu          sync.RWMutex
	ready       map[string]bool
	unavailable bool
}

var cameraID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")

var managedPath = regexp.MustCompile("^a-[0-9]{1,19}-e-[0-9]{1,19}-[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

func New(cameras []Camera, apiURL, hlsURL, snapshotDir string) (*Catalog, error) {
	catalog := &Catalog{
		cameras: cameras, byID: make(map[string]Camera), apiURL: apiURL,
		hlsURL: hlsURL, snapshotDir: snapshotDir, client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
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

func (c *Catalog) UseCloud(cloud Cloud) { c.cloud = &cloud; c.unavailable = true }

func (c *Catalog) Run(ctx context.Context) {
	var workers sync.WaitGroup
	defer workers.Wait()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	captureSlots := make(chan struct{}, 4)
	next := map[string]time.Time{}
	for {
		var ready map[string]bool
		var err error
		cameras := c.cameras
		if c.cloud != nil {
			cameras, ready, err = c.cloudStatus(ctx)
		} else {
			ready, err = c.readReady(ctx)
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("livestream status: %v", err)
		}
		visible := cameras
		if c.cloud != nil {
			liveArenas := map[string]bool{}
			for _, camera := range cameras {
				if ready[camera.ID] && !programChannel(camera.Name) {
					liveArenas[camera.ArenaID] = true
				}
			}
			visible = make([]Camera, 0, len(cameras))
			for _, camera := range cameras {
				if liveArenas[camera.ArenaID] && !programChannel(camera.Name) {
					visible = append(visible, camera)
				}
			}
		}
		c.mu.Lock()
		c.cameras = visible
		clear(c.byID)
		for _, camera := range visible {
			c.byID[camera.ID] = camera
		}
		c.ready = ready
		c.unavailable = c.cloud != nil && err != nil
		c.mu.Unlock()
		now := time.Now()
		for id := range next {
			if !ready[id] {
				delete(next, id)
			}
		}
		for _, camera := range visible {
			id := camera.ID
			if !ready[id] || now.Before(next[id]) {
				continue
			}
			select {
			case captureSlots <- struct{}{}:
				next[id] = now.Add(30 * time.Second)
				workers.Go(func() {
					defer func() { <-captureSlots }()
					if err := c.capture(ctx, id); err != nil && ctx.Err() == nil {
						log.Printf("snapshot %s: %v", id, err)
					}
				})
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func programChannel(name string) bool {
	return strings.HasPrefix(name, "web-grid-") || strings.HasPrefix(name, model.ProgramFocusPrefix) || strings.HasPrefix(name, model.ProgramOverviewPrefix)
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
		"-threads", "1", "-i", c.hlsURL+"/"+id+HLSPlaylistSuffix, "-an", "-frames:v", "1",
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

func (c *Catalog) Streams() ([]Stream, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.unavailable {
		return nil, fmt.Errorf("livestream catalog unavailable")
	}
	streams := make([]Stream, 0, len(c.cameras))
	for _, camera := range c.cameras {
		stream := Stream{Camera: camera, IsLive: c.ready[camera.ID]}
		if stream.IsLive {
			stream.StreamURL = PublicHLSPrefix + camera.ID + HLSPlaylistSuffix
		}
		if info, err := os.Stat(c.snapshotPath(camera.ID)); err == nil {
			stream.SnapshotURL = "/live/snapshots/" + camera.ID + ".jpg?v=" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
		}
		streams = append(streams, stream)
	}
	return streams, nil
}

func (c *Catalog) OpenSnapshot(id string) (*os.File, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if _, ok := c.byID[id]; !ok {
		return nil, os.ErrNotExist
	}
	return os.Open(c.snapshotPath(id))
}
