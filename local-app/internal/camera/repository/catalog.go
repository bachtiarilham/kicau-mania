package repository

import (
	"fmt"
	"net/url"
	"strings"
	"sync"

	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/camera/model"
	"kicau.local/edge/internal/core/identifier"
)

type Input struct {
	PanX, PanY      float64
	ID              string
	Source          string
	DisplayName     string
	GantanganNumber int
	CropX           float64
	CropY           float64
}

type Catalog struct {
	inputs []Input
	byID   map[string]Input
	base   string
	mu     sync.RWMutex
}

type catalogURLError struct {
	message string
	cause   error
}

func (e *catalogURLError) Error() string {
	return e.message + ": invalid URL syntax (check percent-encoding)"
}
func (e *catalogURLError) Unwrap() error { return e.cause }

func New(inputs []Input, rtspBase string) (*Catalog, error) {
	base, e := url.Parse(rtspBase)
	if e != nil {
		return nil, &catalogURLError{message: "invalid local RTSP hub address", cause: e}
	}
	if base.Scheme != "rtsp" || base.Host == "" {
		return nil, fmt.Errorf("invalid local RTSP hub address")
	}
	if len(inputs) > 25 {
		return nil, fmt.Errorf("NVR supports up to 25 channels")
	}
	c := &Catalog{inputs: append([]Input(nil), inputs...), byID: map[string]Input{}, base: strings.TrimRight(rtspBase, "/")}
	for _, in := range inputs {
		if !identifier.Valid(in.ID) {
			return nil, fmt.Errorf("invalid NVR channel ID")
		}
		if _, ok := c.byID[in.ID]; ok {
			return nil, fmt.Errorf("duplicate NVR channel ID")
		}
		u, e := url.Parse(in.Source)
		if e != nil {
			return nil, &catalogURLError{message: fmt.Sprintf("invalid NVR source for channel %s", in.ID), cause: e}
		}
		if u.Host == "" || (u.Scheme != "rtsp" && u.Scheme != "rtsps") {
			return nil, fmt.Errorf("invalid NVR source for channel %s", in.ID)
		}
		c.byID[in.ID] = in
	}
	return c, nil
}

// Inputs is reserved for infrastructure configuration; it contains credentials.
func (c *Catalog) Inputs() []Input {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]Input(nil), c.inputs...)
}
func (c *Catalog) Channels() []model.Channel {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]model.Channel, 0, len(c.inputs))
	for _, in := range c.inputs {
		out = append(out, model.Channel{ID: in.ID, DisplayName: in.DisplayName, GantanganNumber: in.GantanganNumber, PanX: in.PanX, PanY: in.PanY, CropX: in.CropX, CropY: in.CropY})
	}
	return out
}

func (c *Catalog) SetLayout(inputs []Input) {
	c.mu.Lock()
	defer c.mu.Unlock()
	byID := make(map[string]Input, len(inputs))
	for _, in := range inputs {
		byID[in.ID] = in
	}
	for i := range c.inputs {
		current := &c.inputs[i]
		if in, ok := byID[current.ID]; ok {
			current.GantanganNumber, current.DisplayName = in.GantanganNumber, in.DisplayName
			current.PanX, current.PanY = in.PanX, in.PanY
			current.CropX, current.CropY = in.CropX, in.CropY
		}
	}
}

// HubRTSP resolves a channel to the local MediaMTX RTSP URL, never the upstream.
func (c *Catalog) HubRTSP(id string) (string, error) {
	_, ok := c.byID[id]
	if !ok {
		return "", apperror.ErrNotFound
	}
	return c.base + "/" + id, nil
}

func (c *Catalog) Source(id string) (string, error) {
	in, ok := c.byID[id]
	if !ok {
		return "", apperror.ErrNotFound
	}
	return in.Source, nil
}
