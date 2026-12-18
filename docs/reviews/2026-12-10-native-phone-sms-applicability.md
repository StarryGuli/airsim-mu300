# Android 本机电话／短信构建 152：MU300 适用性核对

2026-12-10（Asia/Shanghai）。只读参考 `ae63bde7b6dc615899963f95d5b859ebd5e08b6e`，
分支 `codex/android-phone-sms`、基线 AirSIM develop `d76f632`，及 `docs/android/native-phone-sms.md`。
没有把功能分支视为已经进入 AirSIM develop 或已发布，没有修改该工作树。

## 结论

本轮无需移植 Android 生产实现。MU300 没有默认电话／默认短信角色或 Android 系统 Provider，
不能复制这些组件，也不能由 UI 入口推导新的 PCM、彩信、送达报告或多卡能力。
本轮仅新增发送回执持久性测试和文档，不改变运行逻辑；此前配对回执、carrier 和 PCM 诊断候选保持原样。

| 源改动 | MU300 对应证据／处理 |
| --- | --- |
| `SMSCommandExecutor.SuccessObserver`，成功后补记本机历史 | Android `StandaloneBridgeApplication` 注册 `LocalSMSProvider.agentSent`，仅默认短信角色写系统已发送记录；异常旁路，不改变已确认的发送结果。MU300 没有系统 Provider／该角色，也没有同类附加历史写入，不增加观察器、不写厂商短信池。 |
| 默认 SMS/MMS、已读写入、通知回复、草稿、运营商 MMS | Android 应用层与系统 Provider 能力，不适用 MU300 原生接收池。MU300 既有 ack 只写私有交付状态，保留原短信；不因本轮宣称 MMS、运营商送达报告或任意原生短信编辑可用。 |
| 本机 Telecom 精确 Call ID 入口 | `CallRepository.localCall` 与 `AirSIMInCallService` 的本机路由／静音／前台入口不适用 OpenWrt。MU300 已有原生稳定 Call ID 和定向控制；不移植 Android 公开 Telecom API。 |
| PCM、Root/Shizuku、远程命令词汇 | 来源本轮未修改这些协议；MU300 通话／PCM、权限和远程命令保持原样。未对客户音频故障做新的修复声明。 |

## 可忽略的显示历史，不等于防重发账本

MU300 `module/module-agent/mu300_sms.go: mu300SendSMS` 在执行原生发送器之前持久写入
`send.json` 未确认栅栏，只在进程成功退出且输出精确原生回执后尝试保存 confirmed 状态。
该文件仅含内容摘要、时间与结果，不是用户可见的本机历史，不额外保存号码／正文。

- 已确认的同号码同内容提交在两分钟内复用结果，重启后仍有效。
- 未确认结果在两分钟内阻止进一步提交；不会自动发送或换工具重试。
- 基带已接受但回执保存失败时，保留未确认栅栏并明确提示 `SMS accepted by modem but receipt not saved; do not resend`。
  不能照搬 Android “旁路历史失败仍成功”的规则，把这个必需持久化失败忽略掉。
- 发送成功表示基带接受，不是运营商送达或收件人已读。当前 1–70 字符等原生限制不因 Android multipart 支持而放宽。

`mu300_sms_sender.go` 仅在原生发送工具缺失时选用固定哈希验证的兼容工具；现有工具失败不会切换发送路径重发。
`mu300_sms_account_test.go: TestMU300CloudSMSSelectionAndReplay` 已覆盖云命令重复与 SIM 选择。
两分钟栅栏不是永久“任何再次发送都拒绝”；本轮不扩大它的时限或改变用户主动重试语义。

## 新增回归

固定 Agent 补丁新增一个测试文件：`module/module-agent/mu300_sms_receipt_lifecycle_test.go`。

1. 确认发送结果可跨 Agent fixture 重启复用，原生发送器只执行一次，原生收件池内容和条数保持不变，账本不保存号码／正文。
2. 用临时目录中的符号链接模拟不可信状态目录，发送前持久化失败时原生发送器零调用；不依赖当前进程是否为 root。
3. 模拟基带接受后状态目录不可写：返回明确“已接受但回执未保存，不要重发”，修复临时存储后仍保留最初未确认栅栏；
   同进程和重启后，同内容／不同内容重复提交都在保护窗口内被拒绝，发送器累计一次。

所有提交函数均为内存假发送器，AT 查询为 fixture，不执行真实设备命令、短信或网络发送。

## 验证与交付

- 完整隔离 Agent `go test -mod=vendor -race -json ./...`：381 个顶层测试、305 个子测试通过；`go vet` 通过。
- 完整补丁重放：76 文件与被测树逐字节一致。前 75 个文件的补丁片段逐字节保留，只追加测试文件。
- 重放树的本轮三个测试、既有云端 SMS 选择／重放和发送工具失败不回退测试通过。
- `git diff --check` 通过；无新依赖或第三方实现，无需因本轮测试重建生产二进制。
- 本轮没有修改网关、LuCI、客户端或生产 Agent 逻辑，不重复整套发布验证；未做真机回归或运营商彩信验证。

独立工作树 `mu300-native-sms-dec10/U30Air`、分支 `codex/mu300-native-sms-review-dec10`；
以当前 develop 的未提交内容为输入，通过哈希保护同步测试补丁、README 和本文，保留其他修改。
未 commit、push、安装或发布。此前生产候选仍需另行打包安装；本轮不能视作旧 Release 已获得新功能。
