package config

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const restreamTargetsKey = "RESTREAM_TARGETS_JSON"
const publicTargetPrefix = "public-"

type ArenaPublicStream struct {
	ChannelID   string `json:"channel_id"`
	Host        string `json:"host"`
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`
	HasPassword bool   `json:"has_password"`
}

func arenaDestinations(base Config, env map[string]string) (map[string]string, error) {
	destinations := maps.Clone(base.Destinations)
	if raw, ok := env[restreamTargetsKey]; ok {
		destinations = nil
		if json.Unmarshal([]byte(raw), &destinations) != nil {
			return nil, ErrArenaInvalid
		}
	}
	if destinations == nil {
		destinations = make(map[string]string)
	}
	return destinations, nil
}

func publicStream(alias, raw string) (ArenaPublicStream, *url.URL) {
	id, ok := strings.CutPrefix(alias, publicTargetPrefix)
	if !ok || !ValidID(id) || id == ArenaCameraID {
		return ArenaPublicStream{}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "rtmps" || u.Hostname() == "" || u.User != nil ||
		u.Path != "/"+id || u.Fragment != "" {
		return ArenaPublicStream{}, nil
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 2 || len(query["user"]) != 1 || len(query["pass"]) != 1 ||
		query.Get("user") == "" || query.Get("pass") == "" {
		return ArenaPublicStream{}, nil
	}
	return ArenaPublicStream{ChannelID: id, Host: u.Host, Username: query.Get("user"), HasPassword: true}, u
}

func publicStreamViews(destinations map[string]string) []ArenaPublicStream {
	views := make([]ArenaPublicStream, 0)
	for _, alias := range slices.Sorted(maps.Keys(destinations)) {
		if view, target := publicStream(alias, destinations[alias]); target != nil {
			views = append(views, view)
		}
	}
	return views
}

func updatePublicStreams(destinations map[string]string, channels []Channel, streams []ArenaPublicStream) (map[string]string, error) {
	if len(streams) > 24 {
		return nil, ErrArenaInvalid
	}
	next := maps.Clone(destinations)
	for alias, raw := range destinations {
		if _, managed := publicStream(alias, raw); managed != nil {
			delete(next, alias)
		}
	}
	for _, stream := range streams {
		id := stream.ChannelID
		alias := publicTargetPrefix + id
		_, exists := next[alias]
		hasChannel := slices.ContainsFunc(channels, func(ch Channel) bool { return ch.ID == id })
		if !hasChannel || !ValidID(alias) || id == ArenaCameraID || exists {
			return nil, ErrArenaInvalid
		}
		hostInput := strings.TrimSpace(stream.Host)
		host, err := url.Parse("rtmps://" + hostInput)
		if err != nil || host.Hostname() == "" || host.Host != hostInput || host.User != nil || host.Path != "" ||
			host.RawQuery != "" || host.ForceQuery || host.Fragment != "" {
			return nil, ErrArenaInvalid
		}
		if host.Port() != "" {
			port, err := strconv.Atoi(host.Port())
			if err != nil || port < 1 || port > 65535 {
				return nil, ErrArenaInvalid
			}
		}
		username := strings.TrimSpace(stream.Username)
		password := stream.Password
		if password == "" {
			prior, target := publicStream(alias, destinations[alias])
			if target == nil || !strings.EqualFold(prior.Host, host.Host) || prior.Username != username {
				return nil, ErrArenaInvalid
			}
			next[alias] = destinations[alias]
			continue
		}
		if username == "" || len(username) > 256 || len(password) > 1024 || strings.ContainsAny(username+password, "\x00\r\n") {
			return nil, ErrArenaInvalid
		}
		host.Path = "/" + id
		host.RawQuery = url.Values{"user": {username}, "pass": {password}}.Encode()
		next[alias] = host.String()
	}
	return next, nil
}
