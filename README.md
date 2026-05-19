# Stock Agent · 基于 Eino 的 A 股分析智能体

一个用 Go 语言、基于字节跳动 [Eino](https://github.com/cloudwego/eino) 框架构建的中国 A 股股票分析 Agent。具备：

- 🤖 **可对话的 AI 分析师**：基于 Eino ReAct Agent，自动编排技术面/估值/动量/风险等技能，给出综合建议。
- 🧩 **可插拔的 Skill 框架**：内置 4 个技能，新增技能只需实现 `skill.Skill` 接口并注册。
- 📋 **股票管理**：股票列表 / 关注开关 / 软删除 / 跟踪元数据全部入库（SQLite 默认）。
- ⏰ **定时调度**：盘前分析、开盘判定、午盘小结、收盘复盘、每日总结，CRON 可定制。
- 👀 **实时盯盘**：交易时段定时抓取行情，自动识别异动 / 止盈 / 止损 / 追踪止损信号。
- 💬 **微信交互**：支持企业微信群机器人 Webhook、个人微信（openwechat 扫码登录）两种通道。
- 🗄 **完整数据沉淀**：股票、行情、K 线、分析记录、技能子结果、交易信号全部落库，便于回溯。

> ⚠️ 投资有风险，本项目只用于研究与学习，所有结论不构成投资建议。

---

## 目录结构

```
.
├── cmd/stockagent           // main 入口
├── configs/                 // 配置示例
├── internal/
│   ├── agent/               // Eino ReAct Agent 与 Tools
│   ├── config/              // 配置加载
│   ├── db/                  // GORM 初始化
│   ├── indicators/          // 技术指标库
│   ├── market/              // A 股行情数据源（腾讯财经）
│   ├── model/               // GORM 模型
│   ├── monitor/             // 实时盯盘
│   ├── notify/              // 通知接口
│   ├── repository/          // DAO
│   ├── scheduler/           // 定时调度
│   ├── session/             // IM 指令路由
│   ├── skill/               // 分析技能（technical/valuation/momentum/risk）
│   └── wechat/              // 微信通道（个人 / 企业群机器人）
└── Makefile
```

---

## 快速开始

### 1. 准备环境

- Go 1.22+
- 一个 OpenAI 兼容 API Key（推荐 DeepSeek / Kimi / 通义千问，国内可直连）
- 可选：企业微信群机器人 Webhook URL

### 2. 配置

```bash
cp configs/config.example.yaml configs/config.yaml
export LLM_API_KEY=sk-xxxxxxxx
export WECHAT_WEBHOOK_URL="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx"
```

按需修改 `configs/config.yaml`：`llm.base_url`、`market.realtime_interval_seconds`、`risk.*`、`schedule.*` 等。

### 3. 编译运行

```bash
make build
./bin/stockagent -config configs/config.yaml             # 启动完整服务
./bin/stockagent -config configs/config.yaml -mode once  -codes "600519,000001" -scene close
./bin/stockagent -config configs/config.yaml -mode ask   -prompt "宁德时代当前能买吗？"
make test                                                # 跑单元测试
```

---

## 微信使用方式

### 企业微信群机器人（推荐）

在 `configs/config.yaml` 中：

```yaml
wechat:
  mode: work_webhook
  webhook_url: ${WECHAT_WEBHOOK_URL}
```

Stock Agent 会主动把：

- 启动状态、定时分析报告、止盈/止损/异动等交易信号

通过群机器人 Markdown 消息推送到指定群聊。

### 个人微信（openwechat 扫码）

```yaml
wechat:
  mode: personal
  personal:
    hot_login_file: data/wechat.hot
    listen_groups: ["A股研究小组"]
    listen_friends: ["小明"]
  notify:
    groups: ["A股研究小组"]
    users: ["小明"]
```

首次启动后，终端会输出二维码，扫码登录。之后该账号在 `listen_groups` / `listen_friends` 范围内收到消息时（群里需 @机器人），Agent 会按下面的指令解析并回复：

```
help                          指令帮助
list                          已跟踪股票
add 600519 贵州茅台            加入跟踪
remove 600519                 移除
watch on|off 600519           关闭/开启关注
analyze 600519,000001 close   立即分析
skills                        查看分析技能
buy 600519 100 1700           记录建仓 (100 股 / 1700 元)
sell 600519                   平仓
positions                     查看持仓
（其他文本将走 AI Agent 自然语言分析）
```

> 网页版微信被官方限制，个人微信通道仅供测试，正式部署强烈推荐企业微信。

---

## 新增分析技能

技能即 `internal/skill.Skill` 接口的实现，输出会被 ReAct Agent 自动调用与综合：

```go
type MyBreakoutSkill struct{}

func (s *MyBreakoutSkill) Name() string        { return "breakout" }
func (s *MyBreakoutSkill) Description() string { return "突破信号：近 60 日新高 + 放量。" }
func (s *MyBreakoutSkill) Run(ctx context.Context, in *skill.Input) (*skill.Output, error) {
    // 基于 in.KLines / in.Quote 自定义打分
    return &skill.Output{Skill: s.Name(), Score: 30, Verdict: skill.VerdictBuy, Summary: "..."}, nil
}
```

注册：

```go
registry.Register(&MyBreakoutSkill{})
```

LLM Agent 会自动通过 `list_skills` / `run_skill` 工具发现并调用它。

---

## 数据库表

默认 SQLite (`data/stock.db`)，自动迁移：

| 表 | 用途 |
| --- | --- |
| `stocks` | 跟踪的股票 |
| `positions` | 持仓与风控参数 |
| `quotes` | 行情快照 |
| `k_lines` | 日 K 数据 |
| `analysis_records` | Agent 分析输出 |
| `skill_results` | 技能子结果 |
| `trade_signals` | 交易/异动信号 |

如需切换 MySQL/Postgres，扩展 `internal/db/db.go` 即可。

---

## 定时调度默认计划

| Cron | 场景 |
| --- | --- |
| `0 15 9 * * 1-5` | 09:15 盘前分析 |
| `0 35 9 * * 1-5` | 09:35 开盘判定 |
| `0 35 11 * * 1-5` | 11:35 午盘小结 |
| `0 5 15 * * 1-5` | 15:05 收盘复盘 |
| `0 0 20 * * *` | 20:00 全市场每日总结 |

可在 `configs/config.yaml` 修改。

---

## 设计要点

- **Eino ReAct Agent**：使用 `flow/agent/react.NewAgent` 编排 LLM + 工具集，工具通过 `compose/utils.InferTool` 自动从 Go struct 推导 JSON Schema，对上层完全屏蔽 LLM 工具调用细节。
- **风控分层**：单票风控参数（止盈/止损/追踪止损/仓位上限）可继承全局配置，也可覆盖。
- **去重防轰炸**：同类信号 10 分钟内只推送一次。
- **多通道通知**：`notify.Notifier` 接口允许同时挂 WebHook + 个人微信，未来可接入飞书/钉钉/邮件等。

---

## 开发命令速查

```bash
make build       # 编译
make test        # 全量测试
make vet         # go vet
make tidy        # go mod tidy
make once CODES="600519" SCENE=close
make ask PROMPT="今天的市场如何？"
```

---

## 许可证

Apache-2.0
