package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"airsim.local/mu300/internal/gateway"
	"airsim.local/mu300/internal/pairing"
)

func TestPairingRegistrationProofIndependentOfRoute(t *testing.T) {
	for _, local := range []bool{false, true} {
		for _, route := range []string{"absent", "available", "not-requested"} {
			t.Run(fmt.Sprint(local)+"/"+route, func(t *testing.T) {
				count := 0
				d := pairingFixture(t, func(r *http.Request) (*http.Response, error) {
					count++
					var reg map[string]any
					if err := json.NewDecoder(r.Body).Decode(&reg); err != nil {
						t.Fatal(err)
					}
					if reg["e2e_key"] != nil || reg["vowlan_secret"] != nil || reg["android_agent_id"] != "mu300-test" {
						t.Fatal("gateway fields leaked or identity not replaced")
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"configured":false,"cloud_enabled":false}`))}, nil
				})
				store := filepath.Join(t.TempDir(), "keys.json")
				var err error
				d.gateway, err = gateway.New(store, d.deviceID)
				if err != nil {
					t.Fatal(err)
				}
				d.settings.ControlPort = 8581
				d.settings.PCMPort = 8582
				d.directHosts = map[string]bool{"192.168.78.1": route != "absent"}
				s, err := pairing.New(time.Now())
				if err != nil {
					t.Fatal(err)
				}
				d.session = s
				reg := pairingRegistrationFixture(7)
				reg["local_mode"] = local
				reg["android_agent_id"] = "client-supplied-identity"
				normalized, _ := json.Marshal(reg)
				// Different whitespace/key layout must be hashed exactly, not reserialized.
				plain := append([]byte(" \n"), normalized...)
				plain = append(plain, []byte("\n \t")...)
				body := encryptedPairingBytes(t, s, s.Code, plain)
				var claim pairing.Claim
				json.Unmarshal(body, &claim)
				claim.WantDirect = route != "not-requested"
				body, _ = json.Marshal(claim)
				r := httptest.NewRequest("POST", "/pair/v1/claim", bytes.NewReader(body))
				r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.78.1"), Port: 8580}))
				w := httptest.NewRecorder()
				d.claim(w, r)
				var reply map[string]any
				json.Unmarshal(w.Body.Bytes(), &reply)
				if w.Code != 200 || reply["configured"] != true {
					t.Fatal("registration failed", w.Code)
				}
				key, _ := base64.RawURLEncoding.DecodeString(reg["vowlan_secret"].(string))
				digest := sha256.Sum256(plain)
				mac := hmac.New(sha256.New, key)
				fmt.Fprintf(mac, "AIRSIM-PAIR-ACK1\n%s\n%s\n%s\n%x", s.ID, claim.ClientPublic, d.deviceID, digest)
				if reply["registration_proof"] != base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) {
					t.Fatal("proof not bound to exact original registration")
				}
				restored, err := gateway.New(store, d.deviceID)
				if err != nil || len(restored.Clients()) != 1 {
					t.Fatal("ack before durable gateway save", err)
				}
				if (count == 0) != local || count > 1 {
					t.Fatal("local/cloud registration changed", count)
				}
				if reply["pcm_ready"] != nil || reply["e2e_key"] != nil || reply["vowlan_secret"] != nil {
					t.Fatal("secrets or fabricated readiness in response")
				}
				if route == "available" {
					want := gateway.Sign(key, fmt.Sprintf("AIRSIM-DIRECT1\n%s\n%s\n%s\n8581\n8582", s.ID, claim.ClientPublic, d.deviceID))
					if reply["route_proof"] != want || reply["control_port"] != float64(8581) || reply["pcm_port"] != float64(8582) {
						t.Fatal("route proof changed")
					}
				} else if reply["route_proof"] != nil || reply["control_port"] != nil || reply["pcm_port"] != nil {
					t.Fatal("unavailable/unrequested route advertised")
				}
				replay := httptest.NewRecorder()
				d.claim(replay, httptest.NewRequest("POST", "/pair/v1/claim", bytes.NewReader(body)))
				if replay.Code != 410 || strings.Contains(replay.Body.String(), "registration_proof") {
					t.Fatal("replayed registration acknowledged")
				}
			})
		}
	}
}

func TestPairingRejectsUnimplementedSMSKeyBeforeForwarding(t *testing.T) {
	for _, local := range []bool{false, true} {
		for _, value := range []any{nil, "", strings.Repeat("k", 43), 123} {
			t.Run(fmt.Sprintf("%t/%T/%v", local, value, value), func(t *testing.T) {
				d := pairingFixture(t, func(*http.Request) (*http.Response, error) { t.Fatal("SMS key forwarded to Agent"); return nil, nil })
				s, _ := pairing.New(time.Now())
				d.session = s
				reg := pairingRegistrationFixture(8)
				reg["local_mode"] = local
				reg["e2e_key"] = value
				w := httptest.NewRecorder()
				d.claim(w, httptest.NewRequest("POST", "/pair/v1/claim", bytes.NewReader(encryptedPairingClaim(t, s, s.Code, reg))))
				if w.Code != 400 || !strings.Contains(w.Body.String(), "e2e_sms_unsupported") || strings.Contains(w.Body.String(), "registration_proof") || len(d.gateway.Clients()) != 0 || d.paired {
					t.Fatal("unsaved encryption key acknowledged")
				}
			})
		}
	}
}

func TestPairingCloudStorageFailureHasNoRegistrationProof(t *testing.T) {
	requests := 0
	d := pairingFixture(t, func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"configured":false}`))}, nil
	})
	store := filepath.Join(t.TempDir(), "keys.json")
	var err error
	d.gateway, err = gateway.New(store, d.deviceID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(store+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := pairing.New(time.Now())
	d.session = s
	w := httptest.NewRecorder()
	d.claim(w, httptest.NewRequest("POST", "/pair/v1/claim", bytes.NewReader(encryptedPairingClaim(t, s, s.Code, pairingRegistrationFixture(9)))))
	if requests != 1 || w.Code != 500 || strings.Contains(w.Body.String(), "registration_proof") || d.paired || len(d.gateway.Clients()) != 0 {
		t.Fatal("partial cloud save acknowledged")
	}
}

func TestMU300PairInfoDoesNotAdvertiseSMSKeyStorage(t *testing.T) {
	s, _ := pairing.New(time.Now())
	d := &daemon{session: s}
	w := httptest.NewRecorder()
	d.pairInfo(w, httptest.NewRequest("GET", "/pair/v1/info", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "e2e_sms") {
		t.Fatal("unsupported SMS E2E capability advertised")
	}
}
