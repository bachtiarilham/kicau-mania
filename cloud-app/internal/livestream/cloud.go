package livestream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Cloud struct {
	Base string
	Key  string
}

type permissionedCamera struct {
	Camera
	PublisherID string `json:"publisher_id"`
}

func (c Cloud) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Base, "/")+"/internal/livestream"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Livestream-Key", c.Key)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (c *Catalog) Authorize(w http.ResponseWriter, r *http.Request) {
	if c.cloud == nil {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
	var action struct {
		Action   string `json:"action"`
		Protocol string `json:"protocol"`
		Path     string `json:"path"`
	}
	if err != nil || json.Unmarshal(body, &action) != nil || !managedPath.MatchString(action.Path) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if action.Action == "read" && action.Protocol == "hls" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if action.Action != "publish" || action.Protocol != "rtmp" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	req, err := c.cloud.request(r.Context(), http.MethodPost, "/authorize", bytes.NewReader(body))
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	resp, err := c.client.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 4096))
}

func (c *Catalog) cloudCameras(ctx context.Context) ([]permissionedCamera, error) {
	req, err := c.cloud.request(ctx, http.MethodGet, "/cameras", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloud cameras: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Success bool                 `json:"success"`
		Data    []permissionedCamera `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if !out.Success {
		return nil, fmt.Errorf("cloud cameras unavailable")
	}
	return out.Data, nil
}

type mediaPath struct {
	Name   string `json:"name"`
	Ready  bool   `json:"ready"`
	Source *struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"source"`
}

func (c *Catalog) mediaPaths(ctx context.Context) ([]mediaPath, error) {
	var paths []mediaPath
	for page := 0; ; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiURL+"/v3/paths/list?itemsPerPage=100&page="+strconv.Itoa(page), nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, err
		}
		var result struct {
			PageCount int         `json:"pageCount"`
			Items     []mediaPath `json:"items"`
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("MediaMTX paths: HTTP %d", resp.StatusCode)
		}
		err = json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		paths = append(paths, result.Items...)
		if page+1 >= result.PageCount {
			return paths, nil
		}
	}
}

func (c *Catalog) cloudStatus(ctx context.Context) ([]Camera, map[string]bool, error) {
	paths, err := c.mediaPaths(ctx)
	if err != nil {
		return nil, nil, err
	}
	grants, err := c.cloudCameras(ctx)
	if err != nil {
		return nil, nil, err
	}
	cameras := make([]Camera, 0, len(grants))
	allowed := make(map[string]string, len(grants))
	for _, grant := range grants {
		if !managedPath.MatchString(grant.ID) || grant.ArenaID == "" || grant.ArenaName == "" {
			continue
		}
		allowed[grant.ID] = grant.PublisherID
		cameras = append(cameras, grant.Camera)
	}
	ready := map[string]bool{}
	for _, path := range paths {
		if !managedPath.MatchString(path.Name) || path.Source == nil || path.Source.Type != "rtmpsConn" || path.Source.ID == "" {
			continue
		}
		if allowed[path.Name] != path.Source.ID {
			c.kickPublisher(ctx, path.Source.ID)
			continue
		}
		ready[path.Name] = path.Ready
	}
	return cameras, ready, nil
}

func (c *Catalog) kickPublisher(ctx context.Context, id string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/v3/rtmps/conns/kick/"+url.PathEscape(id), nil)
	if err != nil {
		return
	}
	if resp, err := c.client.Do(req); err == nil {
		resp.Body.Close()
	}
}
