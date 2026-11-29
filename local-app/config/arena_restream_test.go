package config

import (
	"errors"
	"net/url"
	"testing"
)

func TestPublicStreamCredentialsAndExistingTargets(t *testing.T) {
	const id = "gantangan01"
	const host = "ingest-dev.megaallstararena.com:1936"
	const password = "example!+$&= secret"
	other := map[string]string{"archive": "rtmps://archive.example.test/stream?token=private"}
	channels := []Channel{{ID: id}}
	next, err := updatePublicStreams(other, channels, []ArenaPublicStream{
		{ChannelID: id, Host: host, Username: "publisher_gantangan01", Password: password},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(next["public-"+id])
	if err != nil || target.Path != "/"+id || target.Query().Get("pass") != password {
		t.Fatal("publisher password or channel path was not preserved")
	}
	views := publicStreamViews(next)
	if len(views) != 1 || !views[0].HasPassword || views[0].Password != "" {
		t.Fatal("public stream settings exposed the password or lost its status")
	}
	unchanged, err := updatePublicStreams(next, channels, views)
	if err != nil || unchanged["public-"+id] != next["public-"+id] {
		t.Fatal("blank password did not retain the existing credential")
	}
	views[0].Host = "other.example.test"
	if _, err := updatePublicStreams(next, channels, views); !errors.Is(err, ErrArenaInvalid) {
		t.Fatal("stored password could be reused on a different host")
	}
	deleted, err := updatePublicStreams(next, channels, nil)
	if err != nil || len(deleted) != 1 || deleted["archive"] != other["archive"] {
		t.Fatal("removing a public stream modified an unrelated destination")
	}
}
