# R31 · 双内核音频、云端接通同步与首页充电控制（开发预览）

2026-12-18 发布，基于 develop。适用于 U30 Air 的 OpenWrt APK v3。项目由社区独立维护。

**历史版本按 1031 分界，R12 适用于 1031 之前的系统，R16 适用于 1031 之后的系统。** 安装 R31 必须同时匹配机型、内核及配置。

## 升级前请确认

- 原有 `5.4.254-gb50db5b6224c` 继续使用 R16 音频方案。已验证基础系统为 mu300-linux v2026.10.30.1。
- 新增实验性 `6.18.67` 音频支持，限基于 v2026.12.08.1 的 U30 Air 专用 DSP 预留构建。原厂同版本、6.18.60、7.3.1 和 F50 均不在支持范围。感谢 [LittleNineTails 的 PR #8](https://github.com/kai-wu-cortex/airsim-mu300/pull/8)。请先看[内核选择和回退说明](KERNEL_SELECTION.md)。
- 安装插件不刷写启动镜像、不切换内核、不自动重启。LuCI 音频页默认只生成检查命令。6.18.67 方案不含充电修改。

## 本版变化

- **首页充电控制**位于 LuCI 状态看板的「启动服务」下方。AirSIM 运行且通话、媒体、短信均空闲时，可申请本次连接的固定 5 V PD 充电，最高 3 A。默认关闭，拔线或保护触发后需重新开启。端口合同和电池实测电流分别显示。
- **3A 需要另行适配的 5.4 充电驱动。** 普通系统只升级 APK 会显示读数，缺少驱动时开关置灰。源码附[驱动方案与保护条件](../contrib/airsim-mu300-5.4-power/README.md)，不分发测试设备的启动镜像。
- **云端接通同步**在确认运营商通话状态后上报接通，无需等待 PCM 就绪。补充连接、握手和流中断诊断，保留原有采样率和通话归属检查。接通事件本身不能证明双方已有声音。
- **配对回执**在保存成功后返回 `registration_proof`，独立核验直连路由。MU300 未声明短信 E2E 密钥存储能力。新增短信发送防重发与首次 PCM 失败后的控制回归测试。

## 安装

LuCI 内置更新需开启预览频道。也可结束通话和短信任务，保存配置与回退包后，在设备 SSH 中执行以下命令。先阅读脚本并确认检查通过，再安装。

```sh
cd /tmp
wget -O airsim-install.sh https://github.com/kai-wu-cortex/airsim-mu300/releases/download/v0.1.0-r31/install.sh
cat airsim-install.sh
sh airsim-install.sh --check
sh airsim-install.sh --install
```

一体包为 `luci-app-airsim-0.1.0-r31.apk`。附件另含公钥、校验清单与签名、对应源码及 17 项固定输入的恢复包。普通升级无需下载恢复包。请参阅[部署手册](DEPLOYMENT.md)、[离线恢复](OFFLINE_RECOVERY.md)和[公开 DSP 备用文件的来源与许可边界](DSP_FIRMWARE_PROVENANCE.md)。

公钥 SHA-256 为 `0ce703e76ea4b702194c54b90534d7127874bb38ecda17f7ed6b1add2d2cf1de`。

## 验证范围

网关和隔离 Agent 通过 Go race、vet，85 项 Node 测试通过。USB 连接的 5.4 U30 Air 已通过只读预检。该机保留 R28 通话服务，单独验证了充电驱动启动、状态读取及服务运行时的模拟开启请求。未实测 3 A 升流和温升。R31 整包升级、真实通话、短信和 6.18.67 启动回退仍待实机验收。
