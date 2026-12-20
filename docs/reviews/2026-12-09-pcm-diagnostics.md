# MU300 对 Android PCM 诊断改动的适配

2026-12-09（Asia/Shanghai）。来源：AirSIM 独立分支 `codex/android-dec09` 的
`2401429f42ee8798f435e62ff88cccc3ec3042a7`，及其
`docs/reviews/2026-12-09-android-150-regression.md`。只读核对，未改 AirSIM 工作树。

## 结论与范围

Android 提供的崩溃证据是日志分享触发 `TransactionTooLargeException`，不是已确认的 PCM 根因。
来源评审报告指出 143 → 150 的采集／PCM 泵等源文件无变化；本轮没有重新验证 Android 发布二进制，
也没有故障客户的完整 PCM 异常或 Huawei 真机。不能将 Android 或 MU300 诊断增强表述为无声已修复。

MU300 develop 基线为 `2be9a5910799eccedbcbd4cbb5c145eca20af22c`（R30），叠加已有未提交的
[12 月 7 日接通信令修复](2026-12-07-cloud-carrier-active.md)。固定 Agent 基线仍为 `patches/AIRSIM_BASE`。
本轮先在 `codex/mu300-pcm-diagnostics-dec09` 独立工作树实现和测试，再以输入文件哈希保护同步到本地 develop。
未连接设备；目标当前系统、内核、客户端版本及通话状态均未读取。既有 U30 Air 适配范围不扩大。

## 适用性

| 源改动 | MU300 对应路径与处理 |
| --- | --- |
| Android 私有 content URI 分享，替代整份日志 EXTRA_TEXT | 不适用 Binder 实现。LuCI `view/airsim/manage.js: diagnostics` 已以 Blob 下载 JSON；`cmd/airsim-mu300d/management.go: diagnosticReport` 是类型白名单状态报告，不导出整份原始日志。保持其隐私边界。 |
| 剪贴板限长和中文提示 | 不移植 Android ClipboardManager；本轮不增加复制或分享入口。 |
| Standalone 本机拨号页面进度、防重复点击 | Android UI 专属；不修改客户端或 LuCI 拨号流程。既有设备操作 ID 去重继续保留。 |
| PCM connect／handshake／stream 分阶段及限频记录 | 适用。MU300 原有连接、握手错误和 READY 日志误用“三星”标签，缺少阶段关联和失败限频；本轮补齐。 |
| READY、首帧 | 已有对应证据点。READY 改为正确 MU300 诊断标签；既有 `cloud-call/pcm_first_frame` 的指标与事件保持不变，不重复增加首帧日志。 |
| Android stream_setup 异常 | Go 的 `bridge.set` 没有对应异常返回路径，不制造不存在的阶段。区分实际 `stream_read` 和 `stream_write` 失败。 |
| ACTIVE 与 PCM READY 解耦 | 保留 12 月 7 日已有候选，不回退、不把 ACTIVE 或 answer_ok 当作音频可用证据。 |

## 代码变更

所有 Agent 文件通过 `patches/AirSIM-mu300.patch` 保存：

- `module/module-agent/cloud_call.go`：仅在现有错误与就绪点接入 MU300 诊断；其他平台保留原日志。
- 新增 `mu300_pcm_diagnostics.go`：每个双工 PCM worker 独立的固定阶段计数与五秒限频。
- 新增 `mu300_pcm_diagnostics_test.go`：脱敏、限频、错误分类及真实 loopback 失败路径测试。

新事件类别 `mu300-pcm`：

- `failure`：phase 为 `configuration`、`route`、`connect`、`handshake`、`stream_read`、`stream_write`
  或 `startup_timeout`；各阶段首次即记录，此后五秒最多一条，`failures` 累计包括被抑制的次数。
- `ready`：实际握手完成且通过既有基带状态复核后记录，不代表首帧、可听声音或蜂窝已接通。
- 字段为 attempt、phase、mode=duplex、错误类别及通话身份 SHA-256 截断后的关联值。
  不增加原始错误文本、端点、号码、密钥或音频内容。错误类别区分连接拒绝、超时、EOF、关闭、取消及一般 I/O／协议问题。

新事件写入现有 Agent 有界 debugLog（最多 2000 条／2 MiB），通过既有诊断读取路径查看。
LuCI 的脱敏状态 JSON 不因此自动包含原始 debug 日志；既有原始日志也不因新增字段脱敏而变成可公开分享的内容。
没有新增上传、权限、依赖、网络请求或持久化数据。

本轮不改变采集源、PCM 格式、增益、DSP 所有权、路由、重试预算、超时、媒体状态或控制协议。
早期媒体使用独立只读 HTTP 路径，沿用既有行为；本轮新阶段日志针对接通后的双工路径，不宣称涵盖全部早期媒体或 VoWLAN 故障。

## 实际验证

- 完整隔离 Agent `go test -mod=vendor -race -json ./...`：378 个顶层测试、305 个子测试通过，无 race；
  `go vet -mod=vendor ./...` 通过，包含此前接通信令回归。
- 新增三个顶层测试：同阶段 100 次失败限频、跨阶段首次立即记录、累计计数、未知阶段拒绝、脱敏、
  非 MU300 profile 隔离，以及错误类型识别。
- 三个 loopback 子场景：连接拒绝、畸形 READY、成功 READY＋320 字节首帧后 EOF。
  检查实际路径产生正确阶段，不伪造 active／READY／首帧，不因诊断结束原通话。
- 新补丁 75 个文件全部与被测源码逐字节一致；输入补丁中 72 个未改文件的片段逐字节保留，
  包括已有 carrier 状态保护。仅更新 `cloud_call.go`，新增诊断 helper 和测试。
- 重放源码再次运行本轮与 carrier 回归通过；Linux ARM64、CGO 关闭的静态 Agent 编译通过。
- 本轮没有更改网关、LuCI、短信或打包流程，未重跑整套 Release 校验；没有移除版权声明。

机器日志、源码解包与二进制保留在独立工作树 `out/`，不提交。

## 交付状态

本轮未 commit、push、制作签名安装包、部署或发布；已发布 R30 不包含本轮和 12 月 7 日的候选修改。
实际应用需重新构建插件并安排设备安装及用户测试。没有自动拨号、接听、发送短信或录音。
后续需故障设备从启动至失败的连续诊断，分别核对真实接通、PCM READY、首帧、双向声音和退出；
当前没有证据确认客户 PCM 错误根因，也不宣称新硬件或内核实机通过。
