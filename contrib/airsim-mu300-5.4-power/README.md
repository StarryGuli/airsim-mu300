# U30 Air · OpenWrt 5.4.254 的 5 V / 3 A 充电扩展

这是独立构建的 U30 Air SQC 充电扩展，仅面向内核
`5.4.254-gb50db5b6224c`。它默认在插线后自动尝试固定 5 V / 3 A，
支持温度回差恢复和 LuCI 可调参数；原厂 SQC 主动限流始终优先。

驱动属于启动内存盘，不由 LuCI 或普通 APK 自动安装。该目录只提供
可审计的构建配方，不包含签名或自动刷写逻辑。

## 适配依据

- 固定中兴源码 `b50db5b6224c11db42a246e8fcdaad1e1d59f478` 的设备树给出
  固定 5 V / 3 A Sink PDO、电池 3 A 上限和 4.3 V 电压上限。
- 保留原 PD 驱动，调用其导出的
  `sprd_tcpm_update_sink_capabilities`；`sqc_bq2560x` 显式依赖
  `sprd_tcpm`。
- 源端可以广告 PPS；扩展只在当前合同仍是固定 5 V / 3 A 时工作，
  不接受活动的 PPS 合同。
- `sqc_bq2560x.c` 在 `CONFIG_VENDOR_SQC_CHARGER` 下使用掩码写与读回。
  不修改恒压、终止电流、充电使能、OTG 或电源角色。

## 行为与边界

- 仅支持启用的 `zte,charger-policy-service`、主充电器 `0x6b`、
  `bq25601` / `sgm41511` / `upm6910h` 及匹配的电池参数。
- `u30air_3a` 提供状态和本次连接的升流/退出；状态为
  `off`、`negotiating`、`active` 或 `rollback_pending`。
- `u30air_policy` 接受 `AUTO STOP_C RESUME_C RETRY_S`：
  - `AUTO`：0 或 1
  - `STOP_C`：40–50°C
  - `RESUME_C`：30°C 至低于 `STOP_C`
  - `RETRY_S`：10–600 秒
- 默认自动策略为 `1 45 42 30`。启动阶段合同未稳定时每秒检查，最多 60 秒。
  本驱动因温度、输入电压或寄存器瞬时状态退出后，降至恢复温度后按配置间隔
  自动复查。原厂 SQC 投票限流时不覆盖原厂请求。
- 检查电池健康、温度、电池电压、实测 VBUS、快充阶段和充电芯片状态。
  电池软件电压上限为不足 4.40 V，硬件恒压上限仍为 4.304 V；较高软件上限只吸收
  内阻造成的瞬时测量，不改变恒压控制器。
- UPM6910H 升流前把 VINDPM 从 4.50 V 调到 4.40 V，退出时恢复，避免带载
  VBUS 约 4.50 V 造成周期性误保护。软件下限为 4.30 V，VBUS 低于 4.30 V
  仍会退出；硬件 VINDPM、ACOV、故障与 TCPM 合同检查同时保留。
- 每 250 ms 复查。拔线、休眠、故障、温度、电压或原厂限流触发时恢复本扩展
  提高的字段；回退失败保留 `rollback_pending`。
- 驱动不写 NVRAM。AirSIM 将参数保存到 `/etc/airsim-power.conf`，开机服务
  `u30air-policy` 在节点出现后重新应用。

## AirSIM 接口

- `power_3a` / `power_3a_set`：读取状态和本次连接开关。
- `power_policy` / `power_policy_set`：读取和保存可调参数；写请求需确认。
  后端先写驱动节点，再持久化配置；保存失败会恢复原实时值。
- `u30_led` / `u30_led_set`：调用既有 `mu300-led settings` /
  `mu300-led set KEY VALUE`，管理亮灯超时、灯开关、亮度、开机指示和热警报。
- LuCI 页面显示固定 PD 合同、电池电流、电压、功率、温度及自动策略。
  设备本地按键反馈不在公共页面中重复描述，也不作为 AirSIM PR 的依赖。

## 离线构建

按仓库 `packaging/openwrt-audio/build-kernel.sh` 在隔离 Linux 环境准备只读源码、
原系统配置与完整 `openwrt-Module.symvers`。基线配置规范化 SHA-256 为
`1057cb97e0d2d7f26816e8bf7841faac1153833a01d4893cdc196b75ae6356b3`。
需要 LLVM 12、内核构建工具、Python 3 和 lz4。

```sh
set -eu
recipe="$PWD/contrib/airsim-mu300-5.4-power"
bash "$recipe/compile.sh" /build/zte-u30air /build/out-linux/.config \
  /linux-reference/kernel/u30air.fragment /out /evidence/openwrt-Module.symvers
python3 "$recipe/bundle.py" /inputs/modules.tar.gz /out /out/u30air-5.4.254-pd3a-offline.tar.gz
```

构建先运行 `test.c` 策略模拟，再生成 U30 依赖并校验导出符号 CRC。打包只更新
`modules-u30air/sqc_bq2560x.ko`、启动内存盘内同名模块及摘要；原版 Image、init、
设备分段、通用模块和其他机型内容保持不变。回读时将模块换回原件，必须逐字节
还原原版 CPIO。

## 实机验证

已在 U30 Air（UPM6910H、OpenWrt `v2026.10.30.1`、B 槽）验证：

- 支持广告 PPS 但当前为固定 5 V / 3 A 的充电器；
- 开机及插线自动尝试，瞬时 PD 抖动后自动恢复；
- 45°C 暂停、低于 42°C 后按 30 秒间隔自动恢复；
- 高电量约 4.26 V 时不再被旧的 4.25 V 软件阈值提前切断；低电量高电流时的
  内阻压升也不会被软件误判为恒压完成；
- 连续自动状态下电池电流约 1.9–2.13 A、温度约 42.8–44.5°C，
  VBUS 约 4.39–4.53 V，无 VINDPM 回退；
- AirSIM 后台读写策略与 LED 设置并持久化，重启后恢复；
- Go race/vet、85 项 Node 测试、驱动策略测试及 89 条模块 ABI 记录校验通过。

3 A 能力、温升和退出行为仍应按供电设备、线缆和散热条件实测。出现
`rollback_pending` 持续或明显温升时停止测试并断开充电电源。
