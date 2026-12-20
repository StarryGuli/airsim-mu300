# Shizuku AudioRecord attribution：MU300 适用性核对

2026-12-11（Asia/Shanghai）。只读核对 AirSIM 独立分支 `codex/shizuku-audio-attribution`：
修复提交 `0d138f83d15f2c7f06b975c59d02c1e0fd78bc1d`，前置测试维护
`eeed86f5fa5e8164044ef8700e33b607d838814f`，基线 develop `a07617b`。
说明来源为该树 `docs/android/shizuku-pcm-attribution.md`。不视作已合并或已发布。

## 结论

该修复针对 Android API 31+ 的 AudioRecord／AppOps 归属信息，**不适用于 MU300 OpenWrt 音频采集路径**。
本轮没有移植生产代码、修改协议或增加模拟 Android UID 的逻辑，仅保存本适用性记录。
既有未提交的 carrier、PCM 诊断、配对回执和短信回归保持原样。

## 代码证据

| 源改动 | MU300 对应链路与判断 |
| --- | --- |
| `ShellAttributionContext` 提供真实进程 UID 的 root／com.android.shell 包归属 | MU300 的 Go／ALSA 音频没有 Android Context、AppOps、AttributionSource 或 app_process，不存在需要填入 Android 包名的调用。不能把 shell UID 判断移植为 Linux 音频权限规则。 |
| early／duplex 共用 `PhoneAudioBridge.createAudioRecord`，API31+ root/shell 使用 Builder.setContext | MU300 双工为 `internal/audio/session.go: Bridge.serve`，运行 `mu300-voice audio start dsp`、`arecord`、`aplay`；早期媒体为 `internal/audio/early_media.go` 的独立只读 capture，不调用 AudioRecord。 |
| API34+ `getDeviceId=0` 防止 ContextWrapper 空 base | Android Framework 专属；与 MU300 ALSA card／PCM 设备编号不同，不移植。 |
| 无 Builder 的旧 JVM fixture 回退；真实 Builder／权限失败不重试 | Java 测试夹具适配不适用 Go。MU300 当前工具检查、错误退出及恢复策略继续保留，不据此新增权限失败绕过或第二条采集路径。 |
| Android 两个 flavor 版本一致性检查 | `eeed86f` 只改 `android-standalone/test.sh`；本项目 OpenWrt 插件的构建与版本不由该脚本控制。 |

固定 Agent 应用 MU300 补丁后的 `runtime_profile.go` 将 `mu300-openwrt` 设为原生模块 profile，
不启用 AndroidTelecom；`voice_backend.go` 校验 MU300 backend 必须配合该 profile。
Agent 使用 loopback PCM 桥，不加载本轮 Android Java 类。

MU300 内部采集仍为 48 kHz／双声道，播放为 16 kHz／单声道，经既有重采样输出
8 kHz／单声道／PCM16。源码核对未发现本轮来源提交改变共享握手、READY 或线路格式的内容，
不应为 Android source=3／8 kHz 的采集实现调整 MU300 硬件参数。

## 验证与边界

- 实际执行了来源提交差异、ShellAttributionContext、MU300 双工／早期采集及 profile/backend 代码核对。
- 本轮仅文档，无新增测试或重复构建；没有把来源聊天报告的 Android JVM／构建通过冒充本项目实测。
- 未操作设备、启动 DSP、读取音频、拨号、接听或录音；设备当前状态未知。
- Android attribution 夹具通过不证明厂商 HAL 放行，也不证明客户 ROM 已有真实双向通话。
- 没有运行时代码变化，无需因本轮说明重新构建或安装 MU300。
- 未 commit、push、安装或发布；已有生产候选依旧需要后续打包与实机验收。
