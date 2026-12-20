package main

import (
	"context"
	"testing"
)

func TestU30LEDSettings(t *testing.T) {
	calls := [][]string{}
	a := &deviceAdmin{root: t.TempDir(), run: func(_ context.Context, name string, args []string, _ []byte) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "settings" {
			return []byte(`{"device":"u30air","timeout":60,"network":true,"thermal":"siren"}`), nil
		}
		return []byte("OK\n"), nil
	}}
	r, err := a.dispatch(deviceRequest{Action: "u30_led"})
	if err != nil || r["device"] != "u30air" || r["timeout"] != float64(60) {
		t.Fatal(r, err)
	}
	r, err = a.dispatch(deviceRequest{Action: "u30_led_set", Confirm: true, Key: "thermal", Value: "blink"})
	if err != nil || r["device"] != "u30air" || len(calls) != 3 ||
		calls[1][0] != u30LEDCommand || calls[1][1] != "set" ||
		calls[1][2] != "thermal" || calls[1][3] != "blink" {
		t.Fatal(r, err, calls)
	}
	for _, request := range []deviceRequest{
		{Action: "u30_led_set", Confirm: true, Key: "battery_brightness", Value: "0"},
		{Action: "u30_led_set", Confirm: true, Key: "thermal", Value: "invalid"},
		{Action: "u30_led_set", Confirm: false, Key: "timeout", Value: "60"},
	} {
		if _, err := a.dispatch(request); err == nil {
			t.Fatal("accepted invalid LED setting", request)
		}
	}
}
