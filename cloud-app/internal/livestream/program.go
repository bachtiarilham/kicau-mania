package livestream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kicau.cloud/control/internal/media/model"
)

type ProgramAd struct {
	model.Ad
	URL string `json:"url"`
}

type ProgramTile struct {
	model.ProgramTile
	FocusURL  string `json:"focus_url,omitempty"`
	StreamURL string `json:"stream_url,omitempty"`
}

type ProgramPrimary struct {
	model.PrimaryPlayback
	OverviewURL string `json:"overview_url,omitempty"`
}

type Program struct {
	Primary         *ProgramPrimary `json:"primary,omitempty"`
	ServerTimeMS    int64           `json:"server_time_ms,omitempty"`
	ArenaID         string          `json:"arena_id"`
	ArenaName       string          `json:"arena_name"`
	Mode            string          `json:"mode"`
	Revision        int64           `json:"revision"`
	Ads             []ProgramAd     `json:"ads"`
	StreamURL       string          `json:"stream_url,omitempty"`
	AudioMetricsURL string          `json:"audio_metrics_url,omitempty"`
	Tiles           []ProgramTile   `json:"tiles,omitempty"`
}

func (c *Catalog) Programs(ctx context.Context) ([]Program, error) {
	programs := []Program{}
	if c.cloud == nil {
		return programs, nil
	}
	req, err := c.cloud.request(ctx, http.MethodGet, "/programs", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloud programs: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Success bool `json:"success"`
		Data    []struct {
			Program
			Path                  string `json:"path"`
			OverviewPath          string `json:"overview_path"`
			RunID                 string `json:"run_id"`
			AudioMetricsAvailable bool   `json:"audio_metrics_available"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if !out.Success {
		return nil, fmt.Errorf("cloud programs unavailable")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	now := time.Now().UnixMilli()
	for _, row := range out.Data {
		p := row.Program
		p.AudioMetricsURL = ""
		if p.Primary != nil {
			p.ServerTimeMS = now
			p.Primary.OverviewURL = ""
			if managedPath.MatchString(row.OverviewPath) && c.ready[row.OverviewPath] {
				p.Primary.OverviewURL = PublicHLSPrefix + row.OverviewPath + HLSPlaylistSuffix
			}
		}
		for i := range p.Ads {
			p.Ads[i].URL = PublicProgramsPath + "/" + p.ArenaID + "/ads/" + p.Ads[i].ID
		}
		if p.Mode == model.ProgramModeRound {
			prefix, hasRun := strings.CutSuffix(row.Path, "web-grid-"+row.RunID)
			if row.RunID != "" {
				for i := range p.Tiles {
					tile := &p.Tiles[i]
					if !tile.Focus {
						continue
					}
					slot := strconv.Itoa(i)
					tile.FocusURL = PublicProgramsPath + "/" + p.ArenaID + "/focus/" + row.RunID + "/" + slot
					path := prefix + model.ProgramFocusPrefix + row.RunID + "-" + slot
					if hasRun && managedPath.MatchString(path) && c.ready[path] {
						tile.StreamURL = PublicHLSPrefix + path + HLSPlaylistSuffix
					}
				}
			}
		}
		if p.Mode == model.ProgramModeRound && managedPath.MatchString(row.Path) && c.ready[row.Path] {
			p.StreamURL = PublicHLSPrefix + row.Path + HLSPlaylistSuffix
			if row.AudioMetricsAvailable && row.RunID != "" {
				p.AudioMetricsURL = PublicProgramsPath + "/" + p.ArenaID + model.AudioMetricsSuffix + "?run_id=" + row.RunID
			}
		}
		programs = append(programs, p)
	}
	return programs, nil
}
