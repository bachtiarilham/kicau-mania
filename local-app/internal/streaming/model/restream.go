package model

import (
	"net/url"
	"strings"
)

func ValidSRTDestination(target string) bool {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "srt" || u.Hostname() == "" || u.Port() == "" || u.User != nil || u.Path != "" || u.Fragment != "" {
		return false
	}
	q := u.Query()
	parts := strings.Split(q.Get("streamid"), ":")
	return len(parts) == 4 && parts[0] == "publish" && parts[1] != "" && parts[2] == "publisher" && parts[3] != "" &&
		len(q.Get("passphrase")) >= 32 && len(q.Get("passphrase")) <= 79 && q.Get("mode") == "caller"
}

type RestreamView struct {
	Target  string `json:"target"`
	Channel string `json:"channel_id"`
	State   string `json:"state"`
}
