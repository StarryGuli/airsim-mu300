package main

import (
	"encoding/json"
	"errors"
	"strconv"
)

const u30LEDCommand = "/opt/mu300/bin/mu300-led"

func validU30LEDValue(key, value string) bool {
	switch key {
	case "timeout", "battery_brightness":
		if key == "timeout" && value == "default" {
			return true
		}
		n, err := strconv.Atoi(value)
		if err != nil || strconv.Itoa(n) != value {
			return false
		}
		if key == "timeout" {
			return n >= 0 && n <= 86400
		}
		return n >= 1 && n <= 100
	case "network", "wifi", "battery", "boot":
		return value == "0" || value == "1"
	case "thermal":
		return value == "siren" || value == "blink" || value == "off"
	}
	return false
}

func (a *deviceAdmin) u30LED() (map[string]any, error) {
	if reason := a.u30Board(); reason != "" {
		return nil, errors.New(reason)
	}
	out, err := a.call(5, u30LEDCommand, "settings")
	if err != nil {
		return nil, errors.New("无法读取指示灯设置")
	}
	var data map[string]any
	invalid := errors.New("需要 U30 Air 的完整指示灯设置")
	if json.Unmarshal(out, &data) != nil || data["device"] != "u30air" {
		return nil, invalid
	}
	result := map[string]any{"device": "u30air"}
	for _, k := range []string{"network", "wifi", "battery", "boot", "timeout_default"} {
		v, ok := data[k].(bool)
		if !ok {
			return nil, invalid
		}
		result[k] = v
	}
	for _, k := range []string{"timeout", "battery_brightness"} {
		v, ok := data[k].(float64)
		if !ok || !validU30LEDValue(k, strconv.FormatFloat(v, 'f', -1, 64)) {
			return nil, invalid
		}
		result[k] = v
	}
	mode, ok := data["thermal"].(string)
	if !ok || !validU30LEDValue("thermal", mode) {
		return nil, invalid
	}
	result["thermal"] = mode
	return result, nil
}

func ledMatches(data map[string]any, key, value string) bool {
	if key == "timeout" && value == "default" {
		return data["timeout_default"] == true
	}
	switch v := data[key].(type) {
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64) == value && (key != "timeout" || data["timeout_default"] == false)
	case bool:
		return v == (value == "1")
	case string:
		return v == value
	}
	return false
}

func (a *deviceAdmin) setU30LED(r deviceRequest) (map[string]any, error) {
	if r != (deviceRequest{Action: "u30_led_set", Confirm: true, Key: r.Key, Value: r.Value}) || !validU30LEDValue(r.Key, r.Value) {
		return nil, errors.New("指示灯参数无效")
	}
	runtime, err := managementLock(a.data, false)
	if err != nil {
		return nil, err
	}
	defer runtime.Close()
	lock, err := updateFileLock(a.data, "update-install.lock")
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if _, err := a.u30LED(); err != nil {
		return nil, err
	}
	if _, err := a.call(5, u30LEDCommand, "set", r.Key, r.Value); err != nil {
		return nil, errors.New("指示灯设置未确认，请刷新后重试")
	}
	result, err := a.u30LED()
	if err != nil || !ledMatches(result, r.Key, r.Value) {
		return nil, errors.New("指示灯设置回读不一致，请刷新确认")
	}
	return result, nil
}
