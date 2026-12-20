package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	powerNode       = "/sys/class/power_supply/bq2560x_charger/device/u30air_3a"
	powerPolicyNode = "/sys/class/power_supply/bq2560x_charger/device/u30air_policy"
	powerPolicyConf = "/etc/airsim-power.conf"
	powerPD         = "/sys/class/power_supply/sprd-tcpm-source-psy-sc27xx-pd/"
	powerFG         = "/sys/class/power_supply/sc27xx-fgu/"
)

func (a *deviceAdmin) powerState() string {
	switch state := a.text(powerNode); state {
	case "off", "negotiating", "active", "rollback_pending":
		return state
	}
	return ""
}

func (a *deviceAdmin) powerSupport() string {
	// Older U30 OpenWrt images only have the board-specific DT node.
	// A present but unreadable, empty or conflicting marker is a hard veto.
	const marker = "/etc/mu300-device"
	if _, err := os.Lstat(a.path(marker)); !os.IsNotExist(err) {
		if err != nil || a.text(marker) != "u30air" {
			return "设备标识不匹配，已禁用 3A 充电。"
		}
	}
	if a.text("/sys/firmware/devicetree/base/charger_policy_service/compatible") != "zte,charger-policy-service" {
		return "仅支持已识别的 U30 Air。"
	}
	if a.text("/proc/sys/kernel/osrelease") != verifiedAudioKernel {
		return "仅支持 U30 Air 原版 5.4.254 内核。"
	}
	if a.powerState() == "" {
		return "未检测到 3A 充电驱动，更新 LuCI 不会自动加载驱动。"
	}
	switch a.text("/proc/driver/chg_name") {
	case "bq25601", "sgm41511", "upm6910h":
		return ""
	}
	return "充电芯片未知或尚未适配。"
}

// TCPM current_now is the contract limit in this driver. Only the fuel
// gauge reports measured battery current, which can also be negative.
func (a *deviceAdmin) powerStatus() map[string]any {
	result := map[string]any{"supported": false}
	if reason := a.powerSupport(); reason != "" {
		result["reason"] = reason
	} else {
		result["supported"] = true
		result["state"] = a.powerState()
	}
	for name, file := range map[string]string{
		"battery_ua": powerFG + "current_now", "temp_decic": powerFG + "temp",
		"battery_uv":  powerFG + "voltage_now",
		"contract_uv": powerPD + "voltage_now", "contract_ua": powerPD + "current_now",
	} {
		if n, err := strconv.ParseInt(a.text(file), 10, 32); err == nil {
			result[name] = n
		}
	}
	usbType := a.text(powerPD + "usb_type")
	result["fixed_online"] = a.text(powerPD+"online") == "1" &&
		(strings.Contains(usbType, "[PD]") || strings.Contains(usbType, "[PD_PPS]")) &&
		result["contract_uv"] == int64(5000000) && result["contract_ua"] == int64(3000000)
	return result
}

func parsePowerPolicy(text string) ([4]int, bool) {
	var values [4]int
	fields := strings.Fields(text)
	if len(fields) != len(values) {
		return values, false
	}
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil {
			return values, false
		}
		values[i] = n
	}
	if values[0] < 0 || values[0] > 1 || values[1] < 40 || values[1] > 50 ||
		values[2] < 30 || values[2] >= values[1] || values[3] < 10 || values[3] > 600 {
		return values, false
	}
	return values, true
}

func (a *deviceAdmin) powerPolicy() map[string]any {
	result := map[string]any{"supported": false}
	if reason := a.powerSupport(); reason != "" {
		result["reason"] = reason
		return result
	}
	values, ok := parsePowerPolicy(a.text(powerPolicyNode))
	if !ok {
		result["reason"] = "当前充电驱动不支持可调参数，请先更新驱动。"
		return result
	}
	result["supported"] = true
	result["auto"] = values[0]
	result["stop_c"] = values[1]
	result["resume_c"] = values[2]
	result["retry_s"] = values[3]
	return result
}

func (a *deviceAdmin) writePolicyNode(auto, stop, resume, retry int) error {
	value := fmt.Sprintf("%d %d %d %d\n", auto, stop, resume, retry)
	f, err := os.OpenFile(a.path(powerPolicyNode), os.O_WRONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return errors.New("无法打开充电参数节点")
	}
	n, err := f.WriteString(value)
	closeErr := f.Close()
	if err != nil || closeErr != nil || n != len(value) {
		return errors.New("充电参数未确认，请刷新后重试")
	}
	return nil
}

func (a *deviceAdmin) setPowerPolicy(r deviceRequest) (map[string]any, error) {
	if !r.Confirm || r.Auto == nil || (*r.Auto != 0 && *r.Auto != 1) ||
		r.StopC < 40 || r.StopC > 50 || r.ResumeC < 30 || r.ResumeC >= r.StopC ||
		r.RetryS < 10 || r.RetryS > 600 {
		return nil, errors.New("充电参数超出允许范围")
	}
	if reason := a.powerSupport(); reason != "" {
		return nil, errors.New(reason)
	}
	old, ok := parsePowerPolicy(a.text(powerPolicyNode))
	if !ok {
		return nil, errors.New("当前充电驱动不支持可调参数，请先更新驱动")
	}
	if err := a.writePolicyNode(*r.Auto, r.StopC, r.ResumeC, r.RetryS); err != nil {
		return nil, err
	}
	conf := fmt.Sprintf("AUTO=%d\nSTOP_C=%d\nRESUME_C=%d\nRETRY_S=%d\n",
		*r.Auto, r.StopC, r.ResumeC, r.RetryS)
	if err := a.write(powerPolicyConf, []byte(conf)); err != nil {
		_ = a.writePolicyNode(old[0], old[1], old[2], old[3])
		return nil, errors.New("参数已撤销：无法保存开机配置")
	}
	return a.powerPolicy(), nil
}

func (a *deviceAdmin) setPower(r deviceRequest) (map[string]any, error) {
	if !r.Confirm || (r.Mode != "on" && r.Mode != "off") ||
		r != (deviceRequest{Action: "power_3a_set", Confirm: true, Mode: r.Mode}) {
		return nil, errors.New("请明确确认开启或关闭 3A 充电")
	}
	if reason := a.powerSupport(); reason != "" {
		return nil, errors.New(reason)
	}
	if r.Mode == "on" {
		if kernelConfigDigest(a.path("/proc/config.gz")) != verifiedAudioConfig {
			return nil, errors.New("无法确认 5.4 内核配置，未申请升流")
		}
		if err := a.enablePower(); err != nil {
			return nil, err
		}
	} else if err := a.writePowerNode(false); err != nil {
		// Withdrawal must remain available during a call or maintenance.
		return nil, err
	}
	return a.powerStatus(), nil
}

// The Agent holds a shared management lock for its lifetime. Share it while
// checking idle, but exclude installers, maintenance jobs and concurrent starts.
func (a *deviceAdmin) enablePower() error {
	runtime, err := managementLock(a.data, false)
	if err != nil {
		return errors.New("正在维护设备，暂不能开启 3A 充电")
	}
	defer runtime.Close()
	install, err := updateFileLock(a.data, "update-install.lock")
	if err != nil {
		return errors.New("更新或充电操作进行中，请稍后再试")
	}
	defer install.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if nativeSMSUpdateIdle(ctx, runUpdateCommand) != nil {
		return errors.New("短信正在发送或状态未知，暂不能开启 3A 充电")
	}
	if err := a.idle(); err != nil {
		return err
	}
	if a.powerState() != "off" {
		return errors.New("当前状态已变化，请刷新后再操作")
	}
	return a.writePowerNode(true)
}

// sysfs commands are single writes. Never create/truncate files or retry.
func (a *deviceAdmin) writePowerNode(enable bool) error {
	value := "0\n"
	if enable {
		value = "1\n"
	}
	f, err := os.OpenFile(a.path(powerNode), os.O_WRONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return errors.New("无法打开 3A 充电驱动")
	}
	n, err := f.WriteString(value)
	closeErr := f.Close()
	if err != nil || closeErr != nil || n != len(value) {
		if enable && (errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOLINK)) {
			return errors.New("驱动拒绝升流，请检查固定 5 V PD 电源、电池温度和原厂限流状态")
		}
		return errors.New("充电操作未确认，请重新读取状态，若持续回退请断开充电电源")
	}
	return nil
}
