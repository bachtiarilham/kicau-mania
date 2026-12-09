package server

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestLANListenerRebindPreservesHTTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	defer occupied.Close()
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})}
	h := &lanHTTP{server: server, done: make(chan error, 1)}
	h.serve(listener)
	defer server.Close()
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	check := func() {
		t.Helper()
		res, err := client.Get("http://" + address)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || string(body) != "ok" {
			t.Fatalf("HTTP handler unavailable: %q, %v", body, err)
		}
	}
	check()
	if err := h.rebind(occupied.Addr().String()); err == nil {
		t.Fatal("occupied listener was accepted")
	}
	check()
	_, port, _ := net.SplitHostPort(address)
	if err := h.rebind(net.JoinHostPort("0.0.0.0", port)); err != nil {
		t.Fatal(err)
	}
	check()
	if err := h.rebind(address); err != nil {
		t.Fatal(err)
	}
	check()
}
