package gateway

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Both PCM hops are real TCP. The Agent is synthetic; no modem or device is used.
func TestPCMFailurePreservesLateDialReceiptAndControl(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:7580")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	backendDone := make(chan struct{})
	go func() {
		defer close(backendDone)
		for attempt := 0; attempt < 2; attempt++ {
			c, e := backend.Accept()
			if e != nil {
				return
			}
			c.SetDeadline(time.Now().Add(5 * time.Second))
			r := bufio.NewReader(c)
			line, e := r.ReadString('\n')
			if e != nil || line != "AIRSIMPCM1\n" {
				c.Close()
				return
			}
			if attempt == 0 {
				io.WriteString(c, "INVALID_ACK")
				c.Close()
				continue
			}
			io.WriteString(c, "AIRSIMREADY")
			io.Copy(c, r)
			c.Close()
		}
	}()
	g, err := New(filepath.Join(t.TempDir(), "keys.json"), "mu300-fixture")
	if err != nil {
		t.Fatal(err)
	}
	key := []byte(strings.Repeat("k", 32))
	if err = g.Add(base64.RawURLEncoding.EncodeToString(key)); err != nil {
		t.Fatal(err)
	}
	var hangs, requests atomic.Int32
	dialStarted := make(chan struct{})
	releaseDial := make(chan struct{})
	defer func() {
		select {
		case <-releaseDial:
		default:
			close(releaseDial)
		}
	}()
	g.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		var body string
		switch r.URL.Path {
		case "/api/calls/dial":
			close(dialStarted)
			select {
			case <-releaseDial:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			body = `{"operation_id":"fixture-intent","android_id":"mu300-fixture-call","backend_id":"mu300-fixture-call"}`
		case "/api/calls/operation":
			body = `{"version":1,"operation_id":"fixture-intent","status":"confirmed","android_id":"mu300-fixture-call","backend_id":"mu300-fixture-call","call_state":"active"}`
		case "/api/health":
			body = `{"ok":true,"canonical_call_ids":true,"runtime_profile":"mu300-openwrt","pcm_ready":true}`
		default:
			hangs.Add(1)
			body = `{"error":"unexpected control mutation"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body := []byte(`{"number":"12345","operation_id":"fixture-intent"}`)
	dial := httptest.NewRequest("POST", "/api/calls/dial", strings.NewReader(string(body))).WithContext(ctx)
	stamp := fmt.Sprint(time.Now().Unix())
	nonce := "fixture-dial"
	dial.Header.Set("X-AirSIM-VoWLAN-Version", "1")
	dial.Header.Set("X-AirSIM-VoWLAN-Timestamp", stamp)
	dial.Header.Set("X-AirSIM-VoWLAN-Nonce", nonce)
	dial.Header.Set("X-AirSIM-VoWLAN-Signature", Sign(key, canonical("POST", "/api/calls/dial", body, stamp, nonce)))
	receipt := httptest.NewRecorder()
	dialDone := make(chan struct{})
	go func() { defer close(dialDone); g.ServeHTTP(receipt, dial) }()
	select {
	case <-dialStarted:
	case <-time.After(time.Second):
		t.Fatal("dial did not reach synthetic Agent")
	}
	frontend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer frontend.Close()
	openPCM := func(nonce string) (net.Conn, <-chan struct{}) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			c, e := frontend.Accept()
			if e == nil {
				g.ServePCM(ctx, c)
			}
		}()
		c, e := net.DialTimeout("tcp", frontend.Addr().String(), time.Second)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(2 * time.Second))
		ts := fmt.Sprint(time.Now().Unix())
		_, e = fmt.Fprintf(c, "AIRSIMVWL1 %s %s %s\n", ts, nonce, Sign(key, canonical("PCM", "/v1/pcm", nil, ts, nonce)))
		if e != nil {
			t.Fatal(e)
		}
		return c, done
	}
	wait := func(done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("PCM worker did not release")
		}
	}
	first, firstDone := openPCM("fixture-first")
	ack := make([]byte, len("AIRSIMREADY"))
	if n, e := io.ReadFull(first, ack); e == nil || n != 0 {
		t.Fatal("failed backend fabricated READY", n, e)
	}
	first.Close()
	wait(firstDone)
	events := g.Diagnostics()["events"].(map[string]uint64)
	if events["pcm_backend_not_ready"] != 1 || events["pcm_ready"] != 0 {
		t.Fatal("unexpected failure milestones", events)
	}
	g.mu.Lock()
	busy := g.pcm
	g.mu.Unlock()
	if busy {
		t.Fatal("failed attempt retained PCM reservation")
	}
	// A late control response remains valid after the failed first media attempt.
	close(releaseDial)
	select {
	case <-dialDone:
	case <-time.After(time.Second):
		t.Fatal("lost late dial receipt")
	}
	var result map[string]any
	json.Unmarshal(receipt.Body.Bytes(), &result)
	if receipt.Code != 200 || result["operation_proof"] != Sign(key, "AIRSIM-DIAL1\nfixture-dial\nfixture-intent\nmu300-fixture-call\nmu300-fixture-call") {
		t.Fatal("late identity receipt changed", receipt.Code)
	}
	health := signed(g, "/v1/health", "fixture-health", key)
	var status map[string]any
	json.Unmarshal(health.Body.Bytes(), &status)
	if health.Code != 200 || status["identity_proof"] == "" {
		t.Fatal("health no longer authenticated")
	}
	if _, present := status["pcm_ready"]; present {
		t.Fatal("gateway claimed PCM readiness from Agent/listener metadata")
	}
	retry, retryDone := openPCM("fixture-retry")
	if _, e := io.ReadFull(retry, ack); e != nil || string(ack) != "AIRSIMREADY" {
		t.Fatal("retry did not become ready", e)
	}
	frame := strings.Repeat("x", 320)
	io.WriteString(retry, frame)
	got := make([]byte, len(frame))
	if _, e := io.ReadFull(retry, got); e != nil || string(got) != frame {
		t.Fatal("duplex retry failed", e)
	}
	retry.Close()
	wait(retryDone)
	wait(backendDone)
	// The Android bug scheduled a hangup after 12 seconds. Neither first failure
	// nor established PCM close may synthesize a control request in this gateway.
	time.Sleep(13 * time.Second)
	state := signed(g, "/api/calls/operation?operation_id=fixture-intent", "fixture-state", key)
	var operation map[string]any
	json.Unmarshal(state.Body.Bytes(), &operation)
	if state.Code != 200 || operation["call_state"] != "active" || operation["status_proof"] == nil {
		t.Fatal("control unavailable after PCM close")
	}
	if hangs.Load() != 0 || requests.Load() != 3 || len(g.Clients()) != 1 {
		t.Fatal("media cleanup mutated control or pairing", hangs.Load(), requests.Load())
	}
	events = g.Diagnostics()["events"].(map[string]uint64)
	if events["pcm_ready"] != 1 || events["pcm_closed"] != 1 {
		t.Fatal("established session cleanup incorrect", events)
	}
}
