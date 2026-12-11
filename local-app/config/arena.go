package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/joho/godotenv"
)

const ArenaCameraID = "arena-overview"

var (
	ErrArenaInvalid     = errors.New("invalid arena configuration")
	ErrArenaConflict    = errors.New("arena configuration changed")
	ErrArenaUnavailable = errors.New("arena configuration unavailable")
)

type ArenaSettings struct {
	PublicStreams          *[]ArenaPublicStream `json:"public_streams,omitempty"`
	ServerIP               string               `json:"server_ip"`
	JudgeIPs               []string             `json:"judge_ips"`
	NVRIP                  string               `json:"nvr_ip"`
	Gateway                string               `json:"gateway"`
	Channels               []ArenaChannel       `json:"channels"`
	Revision               string               `json:"revision"`
	RecordingsDir          *string              `json:"recordings_dir,omitempty"`
	EffectiveRecordingsDir string               `json:"effective_recordings_dir,omitempty"`
	ActiveRevision         string               `json:"active_revision,omitempty"`
	ApplyState             string               `json:"apply_state,omitempty"`
	ApplyError             string               `json:"apply_error,omitempty"`
}

type ArenaChannel struct {
	ID              string            `json:"id"`
	IP              string            `json:"ip"`
	Source          string            `json:"source"`
	HasCredentials  bool              `json:"has_credentials"`
	DisplayName     string            `json:"display_name,omitempty"`
	GantanganNumber int               `json:"gantangan_number,omitempty"`
	Calibration     *ArenaCalibration `json:"calibration,omitempty"`
}

func ReadArena(base Config) (ArenaSettings, error) {
	raw, err := ReadArenaEnv(base)
	if err != nil {
		return ArenaSettings{}, err
	}
	return ArenaView(base, raw)
}

func ArenaView(base Config, raw string) (ArenaSettings, error) {
	settings, channels, err := readArena(base, raw)
	if err != nil {
		return ArenaSettings{}, err
	}
	settings.Channels = make([]ArenaChannel, 0, len(channels))
	for _, channel := range channels {
		source, _ := url.Parse(channel.Source)
		hasCredentials := source.User != nil
		ip := channel.IP
		if ip == "" {
			ip = source.Hostname()
		}
		settings.Channels = append(settings.Channels, ArenaChannel{
			ID: channel.ID, IP: ip, Source: source.String(), HasCredentials: hasCredentials,
			DisplayName: channel.DisplayName, GantanganNumber: channel.GantanganNumber, Calibration: channel.Calibration,
		})
	}
	return settings, nil
}

func ArenaSource(base Config, camera ArenaChannel) (string, error) {
	raw, err := ReadArenaEnv(base)
	if err != nil {
		return "", err
	}
	return ArenaSourceFromEnv(base, raw, camera)
}

func ArenaSourceFromEnv(base Config, raw string, camera ArenaChannel) (string, error) {
	_, saved, err := readArena(base, raw)
	if err != nil {
		return "", err
	}
	source, err := arenaSource(camera, saved)
	if err != nil {
		return "", err
	}
	return source.String(), nil
}

func SaveArena(base Config, settings ArenaSettings) error {
	original, err := ReadArenaEnv(base)
	if err != nil {
		return err
	}
	updated, err := PrepareArena(base, original, settings)
	if err != nil {
		return err
	}
	return WriteArenaEnv(base.EnvPath, updated)
}

func PrepareArena(base Config, original string, settings ArenaSettings) (string, error) {
	current, saved, err := readArena(base, original)
	if err != nil {
		return "", err
	}
	if settings.Revision != current.Revision {
		return "", ErrArenaConflict
	}
	directory := *current.RecordingsDir
	if settings.RecordingsDir != nil {
		directory = strings.TrimSpace(*settings.RecordingsDir)
		if directory != "" && !localRecordingDirectory(directory) {
			return "", ErrArenaInvalid
		}
		if directory != "" {
			directory = filepath.Clean(directory)
		}
	}
	base.RecordingsDir = directory
	if !arenaIPv4(settings.ServerIP) || settings.NVRIP != "" && !arenaIPv4(settings.NVRIP) {
		return "", ErrArenaInvalid
	}
	if len(settings.JudgeIPs) > 4 || len(settings.Channels) > 25 {
		return "", ErrArenaInvalid
	}
	judges := make([]string, 0, len(settings.JudgeIPs))
	seen := map[string]bool{settings.ServerIP: true}
	for _, judge := range settings.JudgeIPs {
		if !arenaIPv4(judge) || seen[judge] {
			return "", ErrArenaInvalid
		}
		seen[judge] = true
		judges = append(judges, judge+"/32")
	}
	channels := make([]Channel, 0, len(settings.Channels))
	for _, camera := range settings.Channels {
		if camera.Source == "" {
			continue
		}
		source, err := arenaSource(camera, saved)
		if err != nil {
			return "", err
		}
		ip := camera.IP
		if ip == "" {
			ip = source.Hostname()
		}
		if !arenaIPv4(ip) && ip != source.Hostname() {
			return "", ErrArenaInvalid
		}
		next := Channel{
			ID: camera.ID, IP: ip, Source: source.String(),
			DisplayName: strings.TrimSpace(camera.DisplayName), GantanganNumber: camera.GantanganNumber, Calibration: camera.Calibration,
		}
		for _, previous := range saved {
			if previous.ID == next.ID {
				next.MAC, next.HasAudio = previous.MAC, previous.HasAudio
				if next.GantanganNumber == 0 && next.Calibration == nil {
					next.GantanganNumber, next.Calibration = previous.GantanganNumber, previous.Calibration
				}
				break
			}
		}
		channels = append(channels, next)
	}
	base.LANServerIP, base.NVRIP, base.JudgeReadCIDRs, base.Channels = settings.ServerIP, settings.NVRIP, judges, channels
	_, rtspPort, err := net.SplitHostPort(base.RTSPListen)
	if err != nil {
		return "", ErrArenaInvalid
	}
	rtspHost := "127.0.0.1"
	if len(judges) > 0 {
		rtspHost = "0.0.0.0"
	}
	base.RTSPListen = net.JoinHostPort(rtspHost, rtspPort)
	if len(judges) > 0 {
		httpHost, httpPort, err := net.SplitHostPort(base.Listen)
		if err != nil {
			return "", ErrArenaInvalid
		}
		if strings.EqualFold(httpHost, "localhost") || net.ParseIP(httpHost).IsLoopback() {
			base.Listen = net.JoinHostPort("0.0.0.0", httpPort)
		}
	}
	if validate(base) != nil {
		return "", ErrArenaInvalid
	}
	encoded, err := json.Marshal(channels)
	if err != nil {
		return "", err
	}
	changes := map[string]string{
		"LAN_SERVER_IP": base.LANServerIP, "NVR_IP": base.NVRIP,
		"JUDGE_READ_CIDRS": strings.Join(judges, ","), "CHANNELS_JSON": string(encoded),
		"HTTP_ADDR": base.Listen, "RTSP_ADDR": base.RTSPListen,
		"RECORDINGS_DIR": base.RecordingsDir,
	}
	if settings.PublicStreams != nil {
		values, err := godotenv.Unmarshal(original)
		if err != nil {
			return "", ErrArenaInvalid
		}
		destinations, err := arenaDestinations(base, values)
		if err != nil {
			return "", err
		}
		destinations, err = updatePublicStreams(destinations, channels, *settings.PublicStreams)
		if err != nil {
			return "", err
		}
		base.Destinations = destinations
		if validate(base) != nil {
			return "", ErrArenaInvalid
		}
		targets, err := json.Marshal(destinations)
		if err != nil {
			return "", err
		}
		changes[restreamTargetsKey] = string(targets)
	}
	return patchEnv(original, changes)
}

func WriteArenaEnv(path, contents string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".arena-env-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(contents)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func localRecordingDirectory(dir string) bool {
	volume := filepath.VolumeName(dir)
	return filepath.IsAbs(dir) && !strings.HasPrefix(volume, `\\`) &&
		!strings.ContainsAny(dir, "\x00\r\n")
}

func arenaIPv4(raw string) bool {
	addr, err := netip.ParseAddr(raw)
	return err == nil && addr.Is4() && !addr.IsUnspecified() && !addr.IsMulticast()
}

func arenaSource(camera ArenaChannel, saved []Channel) (*url.URL, error) {
	if !ValidID(camera.ID) || !validURL(camera.Source, "rtsp", "rtsps") {
		return nil, ErrArenaInvalid
	}
	source, _ := url.Parse(camera.Source)
	if source.User != nil {
		return source, nil
	}
	for _, previous := range saved {
		if previous.ID == camera.ID {
			old, _ := url.Parse(previous.Source)
			if old != nil && strings.EqualFold(old.Host, source.Host) {
				source.User = old.User
			}
			break
		}
	}
	return source, nil
}

func ReadArenaEnv(base Config) (string, error) {
	raw, err := os.ReadFile(base.EnvPath)
	if err != nil {
		return "", ErrArenaUnavailable
	}
	return string(raw), nil
}

func ArenaRevision(contents string) string {
	hash := sha256.Sum256([]byte(contents))
	return hex.EncodeToString(hash[:])
}

func readArena(base Config, raw string) (ArenaSettings, []Channel, error) {
	values, err := godotenv.Unmarshal(raw)
	if err != nil {
		return ArenaSettings{}, nil, ErrArenaInvalid
	}
	configuredDir := base.RecordingsDir
	if value, found := values["RECORDINGS_DIR"]; found {
		configuredDir = value
	}
	effectiveDir := base.RecordingsDir
	if effectiveDir == "" {
		effectiveDir = filepath.Join(base.DataDir, "recordings")
	}
	settings := ArenaSettings{ServerIP: base.LANServerIP, NVRIP: base.NVRIP, JudgeIPs: []string{}, RecordingsDir: &configuredDir, EffectiveRecordingsDir: effectiveDir}
	if value, found := values["LAN_SERVER_IP"]; found {
		settings.ServerIP = value
	}
	if value, found := values["NVR_IP"]; found {
		settings.NVRIP = value
	}
	judges := base.JudgeReadCIDRs
	if value, found := values["JUDGE_READ_CIDRS"]; found {
		judges = strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
	}
	for _, cidr := range judges {
		if address, found := strings.CutSuffix(cidr, "/32"); found {
			settings.JudgeIPs = append(settings.JudgeIPs, address)
		}
	}
	channels := base.Channels
	if value, found := values["CHANNELS_JSON"]; found {
		channels = nil
		if err := json.Unmarshal([]byte(value), &channels); err != nil {
			return ArenaSettings{}, nil, ErrArenaInvalid
		}
	}
	for _, ch := range channels {
		if !validURL(ch.Source, "rtsp", "rtsps") {
			return ArenaSettings{}, nil, ErrArenaInvalid
		}
	}
	destinations, err := arenaDestinations(base, values)
	if err != nil {
		return ArenaSettings{}, nil, err
	}
	streams := publicStreamViews(destinations)
	settings.PublicStreams = &streams
	settings.Revision = ArenaRevision(raw)
	return settings, channels, nil
}

func patchEnv(original string, changes map[string]string) (string, error) {
	old, err := godotenv.Unmarshal(original)
	if err != nil {
		return "", ErrArenaInvalid
	}
	result := original
	for _, key := range slices.Sorted(maps.Keys(changes)) {
		value := changes[key]
		line, err := godotenv.Marshal(map[string]string{key: value})
		if err != nil {
			return "", err
		}
		pattern := regexp.MustCompile(`(?m)^[\t ]*(?:export[\t ]+)?` + key + `[\t ]*=[\t ]*(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\r\n]*)[\t ]*(?:#[^\r\n]*)?`)
		matches := pattern.FindAllStringIndex(result, -1)
		switch len(matches) {
		case 0:
			result = strings.TrimRight(result, "\r\n") + "\n" + line + "\n"
		case 1:
			result = result[:matches[0][0]] + line + result[matches[0][1]:]
		default:
			return "", ErrArenaInvalid
		}
	}
	saved, err := godotenv.Unmarshal(result)
	if err != nil {
		return "", ErrArenaInvalid
	}
	for key, value := range old {
		if next, changed := changes[key]; changed {
			value = next
		}
		if saved[key] != value {
			return "", fmt.Errorf("arena configuration cannot preserve %s: %w", key, ErrArenaInvalid)
		}
	}
	for key, value := range changes {
		if saved[key] != value {
			return "", ErrArenaInvalid
		}
	}
	return result, nil
}

func ArenaRuntime(base Config, raw string) (Config, error) {
	settings, channels, err := readArena(base, raw)
	if err != nil {
		return Config{}, err
	}
	values, err := godotenv.Unmarshal(raw)
	if err != nil {
		return Config{}, ErrArenaInvalid
	}
	base.LANServerIP, base.NVRIP, base.Channels = settings.ServerIP, settings.NVRIP, channels
	base.RecordingsDir = *settings.RecordingsDir
	base.JudgeReadCIDRs = nil
	for _, judge := range settings.JudgeIPs {
		base.JudgeReadCIDRs = append(base.JudgeReadCIDRs, judge+"/32")
	}
	base.Listen, base.RTSPListen = values["HTTP_ADDR"], values["RTSP_ADDR"]
	base.Destinations, err = arenaDestinations(base, values)
	if err != nil || validate(base) != nil {
		return Config{}, ErrArenaInvalid
	}
	return base, nil
}
