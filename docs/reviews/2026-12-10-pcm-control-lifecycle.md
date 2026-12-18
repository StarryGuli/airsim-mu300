# 首次 PCM 失败与控制通话生命周期：MU300 适用性核对

2026-12-10（Asia/Shanghai）。来源 Android 提交
`f666f54a86d7312cec6b20a287b1eee58238249b`，独立分支 `codex/android-dec09`，及其
`docs/reviews/2026-12-09-android-150-regression.md` 的 12 月 10 日 follow-up。
AirSIM 工作树只读使用，未修改客户端。

## 结论

MU300 没有 Android `DirectCallOwnership.end → RemoteCallHangupGuard.ownerLost` 这条
首次握手失败后安排 12 秒挂断的路径，不需要机械移植 `pcmClosed` 或 Shizuku Binder 修复。
本轮 **没有新增生产逻辑改动**，只加入实际 TCP 回归和适用性记录。

这不代表客户 ROM 的 PCM 启动原因已解决：原始附件不可读、缺少客户实际异常；本轮也未操作设备。
当前设备型号、版本、连接地址、内核和活动通话未知；既有 U30 Air 支持范围不扩大。
工作基线是 MU300 develop `2be9a5910799eccedbcbd4cbb5c145eca20af22c`，保留此前未提交的
[接通信令修复](2026-12-07-cloud-carrier-active.md)及[PCM 诊断](2026-12-09-pcm-diagnostics.md)。
先在独立分支 `codex/mu300-pcm-ownership-dec10` 验证，再通过输入哈希保护同步到本地 develop。

## 逐项对照

| Android 改动 | MU300 证据与处理 |
| --- | --- |
| 首次未 READY 的 PCM 失败保留控制 lease | `internal/gateway/gateway.go: ServePCM` 失败只关闭上下游 socket、释放 `g.pcm` 互斥占用；没有调用控制 API、删除配对或结束拨号意图。该互斥标记不是 Android 控制 lease。保留既有实现，新增回归。 |
| 晚到拨号回执不因 closed lease 被挂断 | `Gateway.ServeHTTP` 独立代理并签名拨号回执；没有读取 `g.pcm` 或基于媒体失败执行挂断。测试将回执延后至首次 PCM 失败之后，仍验证完整操作身份和签名。 |
| 已建立媒体丢失的精确通话保护 | MU300 不采用 Android 的自动 owner-loss 挂断策略。现有 PCM 断开也只清理媒体；本轮不引入新的自动挂断，不削弱原有控制身份校验。Android 修复后的行为不能作为 MU300 新增挂断规则。 |
| 网关监听不能冒充 PCM ready | `/v1/health` 返回认证身份／能力，不生成 `pcm_ready=true`，也不转发 Agent 的该字段。`ServePCM` 仅在后端完整返回 `AIRSIMREADY` 后转发 READY。新测试覆盖后端错误 ACK 和健康元数据不能冒充 PCM 就绪。 |
| Shizuku 授权与 PCM 启动分离、重试复用 Binder | MU300 没有 Shizuku 或 Binder。原生 AT daemon、音频桥和 DSP 所有权保持原样，不能复制 Android 进程管理代码。 |
| 健康变化不关闭正在拥有通话的网关 | MU300 健康读取没有关闭网关／断开通话动作；`agentIdentity` 为有界只读 HTTP 查询。媒体清理不触发服务重启。 |
| 云端及 Watch 对应路径 | Agent `connectCloudPCM` 出错重试或退出媒体工作，不发送基带挂断；MU300 `stopVoiceRoute` 的外部后端分支仅清理内存状态。`serveWatchPCM` 校验 grant、监测有效性并清理 socket，没有自动调用 hangup。已有身份／终态保护保留。 |

Agent 的 `ensureVoiceRouteListening` 对外部 PCM 后端只确认端点配置并置 ready=false；
`markVoiceBackendHandshakeReady` 才设置握手状态。这个进程内状态不是持续硬件健康证明，
不能用它代替新鲜握手、首帧或实际双向声音，也不把 `Bridge.Status.active` 的资源占用当作可听声音。
音频桥 `internal/audio/session.go` 在工具检查、基带查询、DSP 场景与 ALSA 进程启动后才发送 READY；
READY 仍不证明采集到了有效蜂窝语音。

## 本轮新增回归

`internal/gateway/pcm_control_lifecycle_test.go`：
`TestPCMFailurePreservesLateDialReceiptAndControl`。

- 两跳 PCM 都使用本机真实 TCP；前端临时端口，模拟后端绑定现有协议的 loopback 7580。
  端口占用则测试失败，不连接未知服务；不使用 USB／硬件／真实号码。
- 使用合成配对密钥，通过真实 HMAC 校验发送 PCM 请求；首次后端返回畸形 ACK，客户端收不到假 READY。
- 清理后共享 PCM 占用释放，延迟的模拟 Agent 拨号回执正常签名并返回。
- 健康请求仍可认证，忽略模拟 Agent 的 `pcm_ready=true` 字段。
- 相同配对使用新 nonce 重试，完整 READY 与 320 字节双向回声验证通过。
- 媒体关闭后等待 13 秒，模拟 Agent 没有收到任何自动挂断或其他控制写操作；
  同一操作 ID 仍可获取已签名的 active 状态，配对保留，READY／closed 计数准确。

模拟 Agent 始终维护合成通话状态；测试证明网关没有发送意外控制命令，不代替基带实机状态验收。
既有 Watch 精确身份、撤销、终态和 PCM 检查由完整网关回归继续覆盖。

## 验证结果

- 主仓库 `go test -race -json ./...`：131 个顶层测试、117 个子测试通过，四个包均通过。
- `go vet ./...` 通过。
- 隔离 Agent `go test -mod=vendor -race -json ./...`：378 个顶层测试、305 个子测试通过；
  `go vet -mod=vendor ./...` 通过。
- 固定源码重新解包并重放既有补丁：75 个文件与 12 月 9 日已验证源码逐字节一致。
  `patches/AirSIM-mu300.patch` 与本轮输入哈希一致，没有改写已有修复。
- `git diff --check` 通过。没有新增依赖或修改生产源码，不需因本轮测试重新构建运行二进制。

本轮没有重跑完整 Release／Node／设备检查，也未宣称客户真机通过。
日志仅在独立工作树 `out/`。未 commit、push、安装、发布、拨号、接听、发短信或录音。
此前 12 月 7 日和 9 日的生产修复仍需要后续打包安装，本轮核对不使已发布 R30 自动获得那些改动。
