# MU300 云端接通信令与 PCM 就绪解耦

2026-12-07（Asia/Shanghai）。本轮是 R30 之后的 develop 候选修复，未提交、未部署或发布。

## 来源与复现证据

参考 AirSIM Android 提交 `357f8e2`（`fix(android): publish cloud carrier connection before PCM readiness`）及
`docs/fixes/2026-12-07-cloud-carrier-active-before-pcm.md`。Android Telecom、UI 与本机短信界面不移植；
只适配 MU300 同样存在的云端通话信令耦合。

MU300 基线为 develop `2be9a5910799eccedbcbd4cbb5c145eca20af22c`（R30）。固定上游源码仍为
`patches/AIRSIM_BASE`，生产变更通过 `patches/AirSIM-mu300.patch` 保存。
独立工作树为 `mu300-carrier-dec07/U30Air`，分支 `codex/mu300-carrier-active`。
没有修改 AirSIM iOS／Android 或上游工作树。

原 `cloud_call.go: connectCloudPCM` 虽然在 PCM 建链前后检查实际基带状态，发给媒体 WebSocket
的 `active` 却必须等到 `AIRSIMREADY` 之后。基带已经接通、PCM 握手阻塞时，客户端仍可能等待接通。
新增回归在修复前实际失败：`carrier ACTIVE must arrive without PCM READY: read pipe: i/o timeout`。
这是代码路径与合成环境的确认，客户型号和原始日志尚未提供，不能断言客户现场已修复。

## 实现及边界

- 新增 `module/module-agent/mu300_cloud_carrier.go`：每个已认证 WebSocket 独立观察接通状态。
  成功受理当前会话的 `answer` 后才授权观察器上报，`answer_ok` 本身不代表接通。
- 只接受匹配 call ID／UUID／generation、原生 call ID、方向及当前 Relay 配置的会话。
  使用 MU300 实际 CLCC 的 active／held，并要求快照不超过 2.5 秒、查询无错误、未进入消失宽限期、无结束时间。
  拨号、响铃、等待、断开、过期快照、旧代际、其他通话、纯本地模式均不能生成接通状态。
- 通过既有 `callChanged` 广播即时唤醒，250 毫秒只读轮询补漏；不增加 AT 查询或修改基带状态。
  正常上报按 socket 去重；重复 `answer` 重新核对事实后补报，不重复执行接听操作。
  重连后的 socket 重新等待授权。上下文结束后观察器退出。
- `cloud_call.go` 在媒体工作线程和接听所有权 HTTP 请求前尝试发送带身份的 `active`。
  MU300 的 PCM 握手路径不再另外发送无身份的 `active`；其他平台原有行为保持不变。
- 接通事实和音频可用性仍分开。PCM READY、早期媒体、首帧、媒体健康与失败报告保持原样，
  不把运营商提示音当作接通，也不掩盖实际无声。来电所有权 HTTP 回执不被当作接通依据。
- 通话结束与原生 PCM／DSP 所有权沿用既有实现。当前配置切换仍由 MU300 管理层停服务后执行，
  没有照搬 Android 的动态配置生命周期。

## 文件与验证

本轮补丁涉及四个 Agent 文件：

1. `cloud_call.go`：接入会话观察器，去掉 MU300 握手后的接通信令耦合。
2. `mu300_cloud_carrier.go`：新增状态判断、授权、去重、重放与观察器。
3. `mu300_cloud_carrier_test.go`：新增五个顶层回归，含 54 个子场景。
4. `mu300_cloud_negotiation_test.go`：直接测试 PCM 的场景不再期待 PCM 发送 `active`；仍验证不能伪造接通。

实际完成：

- 阻塞 `AIRSIMREADY` 的本机模拟会话中，已确认基带接通可以先收到有完整身份的 `active`；
  同一握手阻塞期间重放 answer，仍按顺序收到 `answer_ok` 与 `active`。
- 来电／去电各 26 个状态、身份、查询新鲜度及配置场景；未授权、正常去重、重复 answer、结束后拒报、
  新 socket 授权、旧代际拒报、事件唤醒和丢失事件后的轮询恢复均通过。
- 完整隔离 Agent `go test -mod=vendor -race -json ./...`：375 个顶层测试、302 个子测试通过，无 race；
  `go vet -mod=vendor ./...` 通过。
- 完整补丁重新解包、应用后，73 个文件与已测试树逐字节一致；原有 69 个未修改文件的补丁片段逐字节保留。
  重放树的本轮测试及既有 PCM 不伪造接通回归再次通过。
- Linux ARM64 Agent 交叉编译通过，CGO 关闭，静态 AArch64 ELF；`git diff --check` 通过。
- 没有新增依赖或移除版权声明。本轮未改网关／LuCI／短信，未重新执行这些层的完整发布检查。

机器日志、固定源码解包树与构建产物仅在隔离工作树 `out/`，不纳入提交。

## 交付与待验收

需重新构建插件安装包并安装设备，才能实际获得修复；已发布 R30 包不包含本轮代码。
当前未制作签名包、未安装、未自动拨号、未发送短信或录音，也未重新发布 R30。
保持现有受支持 U30 Air 音频范围，不据此宣称 U30L／F50 或新内核实机通过。

后续人工验收应分别确认：真实接通后客户端状态是否及时变化；PCM 就绪前后的提示是否准确；
双向声音、早期运营商语音、挂断、重连是否正常。现有协议已支持带身份的 `active`，本轮无 Relay／客户端协议变更。
