package main

import (
	"encoding/json"
	"errors"
	"strconv"
)

const u30LEDCommand = "/opt/mu300/bin/mu300-led"

func validU30LEDValue(key, value string) bool {
	switch key {
	case "timeout":
		if value == "default" {
			return true
		}
		n, err := strconv.Atoi(value)
		return err == nil && n >= 0 && n <= 86400
	case "network", "wifi", "battery", "boot":
		return value == "0" || value == "1"
	case "network_brightness", "wifi_brightness", "battery_brightness":
		n, err := strconv.Atoi(value)
		return err == nil && n >= 1 && n <= 100
	case "thermal":
		return value == "siren" || value == "blink" || value == "off"
	default:
		return false
	}
}

func (a *deviceAdmin) u30LED() (map[string]any, error) {
	out, err := a.call(5, u30LEDCommand, "settings")
	if err != nil {
		return nil, errors.New("无法读取指示灯设置")
	}
	var result map[string]any
	if json.Unmarshal(out, &result) != nil || result == nil {
		return nil, errors.New("指示灯设置响应无效")
	}
	return result, nil
}

func (a *deviceAdmin) setU30LED(r deviceRequest) (map[string]any, error) {
	if !r.Confirm || !validU30LEDValue(r.Key, r.Value) {
		return nil, errors.New("指示灯参数无效")
	}
	if _, err := a.call(5, u30LEDCommand, "set", r.Key, r.Value); err != nil {
		return nil, errors.New("指示灯设置未确认，请刷新后重试")
	}
	return a.u30LED()
}
