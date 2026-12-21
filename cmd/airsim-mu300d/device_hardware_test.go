package main

import (
	"context"
	"fmt"
	"testing"
)

func TestU30LEDSettings(t *testing.T) {
	a := powerAdmin(t)
	a.data = t.TempDir()
	device, mode, writes := "u30air", "siren", 0
	a.run = func(_ context.Context, name string, args []string, _ []byte) ([]byte, error) {
		if name != u30LEDCommand {
			t.Fatal(name)
		}
		if args[0] == "settings" {
			return []byte(fmt.Sprintf(`{"device":"%s","timeout":60,"timeout_default":true,"network":true,"wifi":true,"battery":false,"battery_brightness":90,"boot":false,"thermal":"%s","private":"ignored"}`, device, mode)), nil
		}
		if len(args) != 3 || args[0] != "set" || args[1] != "thermal" || args[2] != "blink" {
			t.Fatal(args)
		}
		writes++
		if writes == 1 {
			mode = "blink"
		}
		return []byte("OK"), nil
	}
	req := deviceRequest{Action: "u30_led_set", Confirm: true, Key: "thermal", Value: "blink"}
	if r, err := a.dispatch(req); err != nil || r["thermal"] != "blink" || r["private"] != nil {
		t.Fatal(r, err)
	}
	mode = "siren"
	if _, err := a.dispatch(req); err == nil {
		t.Fatal("stale LED readback")
	}
	device = "f50"
	if _, err := a.dispatch(req); err == nil {
		t.Fatal("wrong model")
	}
	device = "u30air"
	for _, request := range []deviceRequest{
		{Action: "u30_led_set", Confirm: true, Key: "battery_brightness", Value: "0"},
		{Action: "u30_led_set", Confirm: true, Key: "network_brightness", Value: "50"},
		{Action: "u30_led_set", Confirm: true, Key: "thermal", Value: "invalid"},
		{Action: "u30_led_set", Confirm: false, Key: "timeout", Value: "60"},
		{Action: "u30_led_set", Confirm: true, Key: "timeout", Value: "060"},
		{Action: "u30_led_set", Confirm: true, Key: "timeout", Value: "default", Payload: "x"},
	} {
		if _, err := a.dispatch(request); err == nil {
			t.Fatal(request)
		}
	}
	putAdmin(t, a, "/etc/mu300-device", "f50")
	if _, err := a.dispatch(req); err == nil || writes != 2 {
		t.Fatal("unverified LED write", writes)
	}
}
