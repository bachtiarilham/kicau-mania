package mediamtx

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	decodeErrorThreshold   = 40
	decodeErrorMaxGap      = 2500 * time.Millisecond
	decodeErrorMinDuration = 20 * time.Second
	decodeRecoveryCooldown = 10 * time.Minute
)

var rtspSourceLog = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} (?:WAR|INF) \[path ([^\]]+)\] \[RTSP source\] (.*)$`)

type decodeBurst struct {
	first, last time.Time
}

type decodeRecovery struct {
	bursts map[string]decodeBurst
}

func (r *decodeRecovery) observe(now time.Time, line string) (string, string) {
	match := rtspSourceLog.FindStringSubmatch(line)
	if match == nil {
		return "", ""
	}
	path, message := match[1], match[2]
	if strings.HasPrefix(message, "started") || strings.HasPrefix(message, "stopped") {
		delete(r.bursts, path)
		return "", ""
	}
	countText, _, ok := strings.Cut(message, " decode error")
	if !ok {
		return "", ""
	}
	count, err := strconv.Atoi(countText)
	if err != nil || count < decodeErrorThreshold {
		delete(r.bursts, path)
		return "", ""
	}
	burst := r.bursts[path]
	if burst.last.IsZero() || now.Sub(burst.last) > decodeErrorMaxGap {
		burst.first = now
	}
	burst.last = now
	r.bursts[path] = burst
	if now.Sub(burst.first) < decodeErrorMinDuration {
		return "", ""
	}
	for otherPath, other := range r.bursts {
		if otherPath != path && now.Sub(other.last) <= decodeErrorMaxGap &&
			other.last.Sub(other.first) >= decodeErrorMinDuration {
			return path, otherPath
		}
	}
	return "", ""
}
