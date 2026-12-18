# U30 Air · OpenWrt 5.4.254 的 5 V / 3 A 充电候选

这是单独构建的实验性 SQC 驱动，默认关闭。仅面向 `5.4.254-gb50db5b6224c` 的 U30 Air，
没有接入 AirSIM 插件自动安装、启动脚本、在线升级或内核切换。已验证一台 UPM6910H 设备可启动并读取状态，未验证升流。
不要把本地归档当成已签名的系统更新或直接写入分区。

## 适配依据

- [固定中兴源码](https://github.com/Enceka/android_kernel_zte_ums9620_mifi_u30air/tree/b50db5b6224c11db42a246e8fcdaad1e1d59f478)
  的 `arch/arm64/boot/dts/sprd/bougain/zte_charger_bougain.dtsi` 给出固定 5 V / 3 A
  Sink PDO、电池 3 A 上限和 4.3 V 电压上限。该树还列出 PPS，本扩展不使用 PPS。
- `drivers/power/supply/sprd_fchg_extcon.c` 拿不到电源能力时只给 5 V / 2 A。
  `drivers/usb/typec/tcpm/sprd_tcpm.c` 负责协商及 PS_RDY 后更新当前合同。
  保留原 PD 驱动，调用其导出的 `sprd_tcpm_update_sink_capabilities`。原启动顺序在
  `sqc_bq2560x` 前加载 `sprd_tcpm`，后者成为显式模块依赖。
- `drivers/vendor/common/sqc_v8/sqc_bq2560x.c` 的常规 power_supply 写接口在
  CONFIG_VENDOR_SQC_CHARGER 下会提前返回。补丁在该驱动内使用掩码写及读回，
  不改充电终止电压、充电使能、温控、OTG 寄存器或电源角色。
  [BQ25601 手册](https://www.ti.com/lit/ds/symlink/bq25601.pdf) 和
  [SGM41511 手册](https://www.sg-micro.com/rect/assets/d5875e35-e037-4d49-9050-ad61cb59692c/SGM41511.pdf)
  的 REG02 默认值为 2040 mA，步长 60 mA。芯片额定值不能单独证明整机可持续运行在该电流。

## 行为和边界

- 设备树必须含启用的中兴 charger_policy_service 且电池参数匹配。仅接受主充电器
  0x6b，驱动识别为 bq25601、sgm41511 或 upm6910h。拒绝其他芯片及从充电器。
  旧版 OpenWrt 可能没有 `/etc/mu300-device`，此时 LuCI 使用专用设备树标识。
  已存在但内容异常的机型文件仍会阻止操作。
- 驱动在 I²C 设备上提供仅 root 可读写的 `u30air_3a`，可经
  `/sys/class/power_supply/bq2560x_charger/device/u30air_3a` 查找。
  写 1 只申请本次连接，写 0 退出。读值为 off、negotiating、active 或 rollback_pending。
  active 表示协商和寄存器限值检查通过，实际输入和电池电流需分别测量。
- 仅接受已建立的固定 5 V PD 合同。源端首个固定 PDO 和设备默认 PDO 都须允许 3 A。
  对 bq25601 和 sgm41511，如果当前是驱动的单一 5 V / 2 A、10 W 回退配置且充电检查通过，则只申请一次 15 W，
  最多等 3 秒。只有 TCPM 确认 SNK_READY、5 V、3000 mA 才能提高电流。
  不强制普通 USB、仅 Rp 广播的 Type-C 或其他低功率电源升流。
- 检查电池在位和健康、15 至不足 40 °C、电池 3.3 至不足 4.25 V、实测 VBUS 4.75–5.25 V、
  快充阶段、输入电压调节和故障等状态。bq25601 和 sgm41511 仅把未被 SQC 接管的出厂输入 1 A 和
  充电 2.04 A 提高到各 3 A。已有更低限值或 SQC 限流优先。原先超过 3 A 的输入上限
  会被收紧至 3 A，退出时不恢复更高上限。
- upm6910h 仅接受已生效的固定 5 V / 3 A PD 合同，不主动从 2 A 重新协商。
  原厂驱动以 PN、子型号及 A7 识别芯片。本扩展再核对 REG0B 为 0x14、REG08 为
  0x34、REG01 为 0x9a，且开启前 REG00 为 0x04、REG02 为 0xa2。
  只允许这组实机观测到的 500 mA 输入和 2040 mA 充电限值，SQC 有过限流请求则拒绝。
  退出时按原值回退，保留接管后的系统限制。上述数值来自本机寄存器与固定版中兴驱动，
  升流后的电流和温升仍待实测。
- 每 250 ms 复查，拔线通知会使本次请求失效。温度、合同、供电或硬件状态异常时退出，
  只恢复自己提高且仍保持目标值的字段。SQC 新请求优先。回退遇到 I²C 错误会重试，
  此时不能假定已降流。挂起前若回退失败则拒绝本次挂起。
  不保存跨重启设置，温控或源端能力变化后不自动重新申请。

## LuCI 开关

在已适配的 LuCI 首页「状态看板」中，「充电与供电」位于「启动服务」下方。开关联合控制本次 3A 请求与
固定 5 V PD 协商，关闭只撤销本扩展的申请，原厂 PD 继续工作。设置不写入 UCI 或浏览器。
页面只读轮询，分别展示端口电压与电流上限、电池实测电流和温度。无法确认数值时显示横线。

- LuCI 沿用受认证的 `airsim.device_read` 与 `airsim.device_write`，操作名为
  `power_3a` 和 `power_3a_set`。写请求必须包含明确的 `on` 或 `off` 和确认标志。
- AirSIM 服务运行时也可开启。后端与服务共享运行锁，并使用安装锁排除更新和并发开启。
  开启前核验基带、音频和短信任务空闲，并校验型号、设备树、芯片、驱动节点、内核与配置。
  主机保护通过后，驱动仍会独立判断是否允许升流。拒绝或结果不明时不自动重试。
- 通话或维护时也可退出，只向固定的充电节点写入 0。
  协商中也可以退出。开启后的状态来自驱动回读，回退未完成时保留警示。
- 单独升级 LuCI 不会启用充电驱动。驱动来自启动内存盘，不能仅覆盖根文件系统里的模块。
  部署前检查现有启动镜像、回退副本及音频所有权。原厂更新器含
  `retire_call_audio`，如发现旧版音频扩展需先确认该路径不会删除在用音频。
  不在 LuCI 开关中调用更新器、刷写、热卸载驱动或重启。

## 离线构建

按仓库 `packaging/openwrt-audio/build-kernel.sh` 在隔离 Linux 环境准备只读源码、
原系统配置与完整 `openwrt-Module.symvers`。原料版本见 `third_party/recovery.lock.json`。
基线配置规范化 SHA-256 为 `1057cb97e0d2d7f26816e8bf7841faac1153833a01d4893cdc196b75ae6356b3`。
只在临时目录叠加原版 `u30air.fragment` 来构建外部模块。需要 LLVM 12、
内核构建工具、Python 3 和 lz4。使用临时容器，所有参数传绝对路径。

```sh
set -eu
recipe="$PWD/contrib/airsim-mu300-5.4-power"
bash "$recipe/compile.sh" /build/zte-u30air /build/out-linux/.config \
  /linux-reference/kernel/u30air.fragment /out /evidence/openwrt-Module.symvers
python3 "$recipe/bundle.py" /inputs/modules.tar.gz /out /out/u30air-5.4.254-pd3a-offline.tar.gz
```

构建先运行 `test.c` 模拟电池、TCPM 和寄存器，调用实际控制代码。再用 Kbuild 生成
U30 专用依赖的导出符号，拒绝与基线冲突的 CRC。打包核对原版归档哈希、架构、
vermagic 和全部导入符号版本。仅更新 modules-u30air 下的充电模块、启动内存盘内同名模块
和内存盘摘要。回读时将内存盘充电模块换回原件，要求逐字节还原原版 CPIO。
保留原版 Image、init、设备分段、通用模块与其他机型内容。

### 旧版单段启动镜像

本次测试机 5.4 启动内存盘的 `init` 与通用段不同，且没有通用段中的 `etc/mu300-trial-guard`。
不可直接套用整个通用段。已离线验证只含 `linux-modules/u30air/sqc_bq2560x.ko` 的
附加段能保留现有文件，且模块顺序中 sprd_tcpm 先于充电驱动。离线校验不包含引导验证。
备份和附加段都不能直接写入分区。

## 实机启动验证与待测项

2026-12-18 在一台 U30 Air（UPM6910H，OpenWrt v2026.10.30.1）上通过系统更新器
安装仅增加充电模块的附加段。启动分区读回确认原内核 Image、原始内存盘和其余模块均未变。
重启后系统确认启动成功，充电模块和 TCPM 为 live，LuCI 返回 `supported=true`、`state=off`。
默认关闭时 REG00、REG02 与安装前相同。未操作升流开关，固定 5 V / 3 A 合同在安装前已存在。
实际 3 A 能力、温升与退出回退仍待验证，其他芯片未做实机验证。

先只读核对型号、内核配置、DT、电池、充电芯片、TCPM 和原启动介质，确保可恢复原版。
设备端变更和重启需另行安排。实测应先确认默认行为不变，再用可测量合同的合规供电设备，
核对固定 5 V 合同、输入电流、电池电流、温升、拔线回退、弱电源拒绝和休眠恢复。
出现异常或 rollback_pending 持续时停止测试并断开充电电源。离线测试不证明真机供电能力。
