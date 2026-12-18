# MU300 配对注册保存回执与短信 E2E 边界

2026-12-10（Asia/Shanghai）。来源：AirSIM `codex/android-dec09` 提交
`794e1392bc54fd80c633cf0af8c75b5978334dff` 及其 `docs/reviews/2026-12-10-sms-key-continuity.md`。
只读使用该源码，未修改 iOS、Android 或 Relay。

## 适用性结论

适配通用的 `registration_proof`，使已保存的配对注册可以在直连通话端口不可用时独立确认。
**MU300 当前没有 Android Standalone 的 E2E SMS 密钥存储、封装或轮换实现，不能宣称本轮接入了短信 E2E。**
固定 Go Agent `pushRegistration` 无 `e2e_key` 字段，注册入口严格拒绝未知字段；
原生短信推送路径也没有本轮 Android 的 AES-GCM 封装。`Session.Info` 没有声明 `capabilities.e2e_sms`。

iPhone 根据已协商 capability 决定是否生成／发送 E2E key。普通 MU300 配对不应收到该字段。
若意外收到，本轮在网关解密后、任何 Agent 转发或网关持久保存前，返回 `400 e2e_sms_unsupported`，
包括 local-only 请求。不会静默丢弃密钥并返回看似“已保存”的证明，也不会将密钥传给 Agent／Relay。
没有新增 E2E capability，没有修改短信内容、AES-GCM/AAD 校验或加密降级策略。

iPhone 保留最多三份旧 key／deviceID 七天、同等 Relay URL 归一化以及通知解密逻辑属于客户端，
不复制到设备端。本轮不恢复已丢失的密钥，也不能让 MU300 凭此解密已有 Relay 密文。
要支持 MU300 E2E，还需单独实现和审查密钥存储／轮换、短信封装与投递身份绑定，并完成两端验收。

## 基线与保护

MU300 develop `2be9a5910799eccedbcbd4cbb5c145eca20af22c`，叠加此前未提交的
12 月 7 日 carrier、12 月 9 日 PCM diagnostics、12 月 10 日 PCM lifecycle 测试与文档。
先在独立分支 `codex/mu300-pair-ack-dec10` 验证，再按输入哈希保护同步本地 develop。
Agent 补丁及既有 PCM lifecycle 回归逐字节保持不变。
本轮不涉及设备操作、基带、DSP、内核或采样／通话控制修改。

## 回执协议与保存顺序

使用 claim 内的新 VoWLAN secret 作为 HMAC-SHA256 密钥，签名正文精确为：

```text
AIRSIM-PAIR-ACK1\n<session_id>\n<client_public_key>\n<agent_id>\n<sha256_original_registration_lowercase_hex>
```

末尾无额外换行；输出为不带 padding 的 base64url。哈希输入是 `Session.Open` 返回的原始明文字节，
不是删除 `vowlan_secret`、注入设备身份后重新序列化的 JSON，也不规范化空白。
回执不会回传明文、密钥或摘要输入；保存流程结束后清理解密字节和临时解码密钥。

云端注册顺序为：认证并解密 → 拒绝不支持的 E2E key → 验证 gateway key →
Agent 严格验证并持久保存 → 验证 Agent 成功响应 → 网关密钥持久保存 → 生成回执。
Agent `pushRegister` 只有在 `pushManager.store` 成功后才返回成功状态；该 store 检查原子写入结果。
纯本地配对不改云端注册，回执只确认已保存的本地网关配对。

Agent 的 `configured=false` 表示推送尚未就绪，不等同于保存失败；沿用既有
`configured=true`（本配对保存确认）与 `push_configured`（云推送就绪）分离的响应。
任一保存／响应校验失败均不生成 `registration_proof`；一次认证 claim 仍只消费一次。

### 与路由证明分离

原实现对 `want_direct_route=true` 且入口没有可用直连路由的请求在解密前返回 503。
现改为独立完成已授权注册：保存成功返回 200 和 `registration_proof`，仅在请求了路由且
`hasDirectRoute` 确认当前入口已绑定时才返回 control_port、pcm_port 与原格式 `route_proof`。
缺少路由时不猜端口、不返回路由证明，不声明 PCM ready。

新版 iPhone 可先验证注册回执，再独立验证通话路由。旧客户端忽略新增字段，仍依赖原路由／健康验证；
没有端口时仍不能建立直连通话，不能将配对保存成功理解为音频可用。
Agent 保存成功而网关保存失败仍是既有的非事务性部分成功：返回失败、不签回执，需要新验证码重试；
本轮不擅自回滚 Agent 配对或宣称跨两份存储具有原子事务。

## 修改文件

- `internal/pairing/acknowledgement.go`：独立 HMAC 回执函数。
- `cmd/airsim-mu300d/main.go`：拒绝不支持的密钥；保存完成后签回执；路由可用性不再提前阻止注册。
- `internal/pairing/acknowledgement_test.go`：跨语言固定向量及六类篡改输入。
- `cmd/airsim-mu300d/pairing_ack_test.go`：加密 claim、持久保存、无路由／未请求路由、E2E 边界与失败路径。
- `pairing_test.go`：支持精确原文字节的加密 fixture；既有失败测试增加无回执断言。
- `main_test.go`：不可用路由不能绕过认证，未认证请求不销毁正常配对窗口。

## 验证

- 独立 Python HMAC 固定向量与 Android、Swift、Go fixture 一致；六类 secret/session/client/agent/内容/格式变化均改变回执。
- 六种 local／cloud 与路由存在／缺失／未请求组合，验证原始空白参与签名、重新打开网关存储可见密钥、
  路由证明保持原格式、无虚构就绪、认证 claim 不可重放。
- 八种不支持的 E2E key／模式组合，在任何 Agent 请求和网关保存之前拒绝。
- Agent 拒绝、非法响应、错误验证码、本地保存失败、云端注册后的网关保存失败均没有成功回执。
- 将新路由／回执回归放回旧 main.go 实际失败：无路由提前 503、其他情形缺少注册证明；恢复修改后通过。
- 完整 `go test -race -json ./...`：136 个顶层测试、137 个子测试通过，四包通过。
  `go vet ./...` 通过；包括此前真实 TCP PCM 生命周期测试。
- Linux ARM64、CGO 关闭的静态 `airsim-mu300d` 编译通过；`git diff --check` 通过。
- 本轮 Agent 源码补丁不变；其完整 race/vet 与 75 文件重放已在同日上一轮通过，没有因本轮重复执行。
  未执行完整 Release／Node／实机配对验收，没有新增依赖或移除许可证声明。

## 交付状态

未 commit、push、制作签名包、安装或发布。已发布 R30 不包含本轮以及此前未提交候选。
应用本轮需重建网关／插件包并安装，再与支持回执的 iPhone 完成人工配对验收；不要求修改或部署 Relay。
测试均使用合成注册、密钥和本地临时存储，没有读取或发送真实短信、改用户配对、拨号或录音。
