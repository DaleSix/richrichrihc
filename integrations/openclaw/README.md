# Stock Agent × 微信 ClawBot（OpenClaw）

通过微信官方 [ClawBot / openclaw-weixin](https://docs.openclaw.ai/channels/wechat) 插件接入时，**微信通道由 OpenClaw Gateway 负责**，**股票分析能力由本仓库的 Stock Agent 负责**。

```
你（微信） ↔ 腾讯 iLink ↔ OpenClaw 微信插件 ↔ OpenClaw Agent
                                              ↓
                              HTTP POST /v1/chat/completions
                                              ↓
                                    Stock Agent（本程序）
```

这样扫码绑定的是 **OpenClaw 的微信机器人联系人**，不会占用你日常主号的登录态。

## 前置条件

- 微信客户端已开启 **ClawBot 插件**（我 → 设置 → 功能 → 插件）
- 本仓库已配置 `configs/config.yaml` 与 `LLM_API_KEY`

## 第零步：安装 OpenClaw（若 `npx ... install` 报「未找到 openclaw」）

系统自带的 Node 22.9 过旧，请用官方脚本安装（会自带 Node 22.22 + OpenClaw）：

```bash
curl -fsSL https://openclaw.ai/install-cli.sh | bash -s -- --no-onboard
echo 'export PATH="$HOME/.openclaw/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc
openclaw --version   # 应 ≥ 2026.3.22
```

或在本仓库执行一键脚本：

```bash
bash integrations/openclaw/setup.sh
```

安装微信插件（**必须在 PATH 含 `~/.openclaw/bin` 的终端里执行**）：

```bash
export PATH="$HOME/.openclaw/bin:$PATH"
npx -y @tencent-weixin/openclaw-weixin-cli install
```

扫码绑定后若中断，可单独重新登录：

```bash
openclaw channels login --channel openclaw-weixin
```

## 第一步：启动 Stock Agent（ClawBot 模式）

`configs/config.yaml`：

```yaml
wechat:
  mode: clawbot
  clawbot:
    listen: "127.0.0.1:8787"
    api_token: "${STOCK_AGENT_API_TOKEN}"   # 与 OpenClaw 里配置的 apiKey 一致
  # 可选：定时任务告警仍走企业微信群机器人
  webhook_url: "${WECHAT_WEBHOOK_URL}"
```

```bash
export LLM_API_KEY=你的密钥
# 必须与 ~/.openclaw/openclaw.json 里 models.providers.stock-agent.apiKey 使用同一令牌
export STOCK_AGENT_API_TOKEN=随机长字符串
echo 'export STOCK_AGENT_API_TOKEN="你的令牌"' >> ~/.zshrc   # 避免 openclaw CLI 报 missing env var
source ~/.zshrc
make build
./bin/stockagent -config configs/config.yaml
```

看到日志 `[clawbot] HTTP API 监听 127.0.0.1:8787` 即表示 API 已就绪。

本地自检：

```bash
curl -s http://127.0.0.1:8787/health
curl -s http://127.0.0.1:8787/v1/chat/completions \
  -H "Authorization: Bearer $STOCK_AGENT_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"model":"stock-agent","messages":[{"role":"user","content":"help"}]}'
```

## 第二步：安装 OpenClaw 微信插件

```bash
npx -y @tencent-weixin/openclaw-weixin-cli install
# 或
openclaw plugins install "@tencent-weixin/openclaw-weixin"
openclaw config set plugins.entries.openclaw-weixin.enabled true
```

## 第三步：把 OpenClaw 模型指向 Stock Agent

将 `openclaw.example.json` 中的片段合并进 `~/.openclaw/openclaw.json`（注意替换 `apiKey` 与路径）：

- 自定义 Provider `stock-agent` → `http://127.0.0.1:8787/v1`
- 默认 Agent 模型设为 `stock-agent/stock-agent`

然后重启 Gateway：

```bash
openclaw gateway restart
```

## 第四步：扫码绑定微信

```bash
openclaw channels login --channel openclaw-weixin
```

用手机微信扫终端二维码并确认。绑定成功后，联系人里会出现 OpenClaw/ClawBot 会话入口，**用主号与之私聊即可**（首次可能需在 OpenClaw 侧批准配对，见 [Pairing](https://docs.openclaw.ai/channels/pairing)）。

```bash
openclaw pairing list openclaw-weixin
openclaw pairing approve openclaw-weixin <CODE>
```

## 支持的对话能力

Stock Agent 的 `session.Router` 会处理微信里的文本，包括：

- 指令：`help`、`list`、`add 600519`、`analyze 600519 close` 等（见主 README）
- 自然语言：走 ReAct Agent + 行情/技能工具

## 与 `personal` 模式的区别

| 模式 | 扫码对象 | 微信身份 |
|------|----------|----------|
| `personal`（openwechat） | 登录**某个个人微信号** | 该号替你收发 |
| `clawbot`（本指南） | 绑定 **OpenClaw 微信通道** | 独立 Bot 联系人，主号仅作为用户 |

## 故障排查

| 现象 | 处理 |
|------|------|
| 微信回复 `Something went wrong...` | 多为 OpenClaw 调 Stock Agent 失败。日志里若见 `400 invalid JSON body`，请 `make build` 后**重启** stockagent（旧进程占 8787 端口） |
| OpenClaw 报模型不可用 | 检查 `models.providers.stock-agent` 与 `agents.defaults.model` |
| 401 from Stock Agent | `STOCK_AGENT_API_TOKEN` 与 OpenClaw `apiKey` 不一致 |
| 微信无回复 | `openclaw channels status --probe`；Gateway 是否运行；stockagent 是否在跑 |
| 插件版本不兼容 | `openclaw --version` 与 `@tencent-weixin/openclaw-weixin` 兼容矩阵 |

OpenClaw 日志位置：`/tmp/openclaw/openclaw-*.log`，可搜索 `stock-agent`、`invalid JSON`。

## 参考链接

- [OpenClaw 微信渠道文档](https://docs.openclaw.ai/channels/wechat)
- [@tencent-weixin/openclaw-weixin](https://www.npmjs.com/package/@tencent-weixin/openclaw-weixin)
- [ClawBot 官方教程](https://openclawlaunch.com/zh/wechat-clawbot)
