// Package session 实现面向微信用户的会话路由：解析指令、调度 Agent、
// 管理跟踪股票与持仓。
package session

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/richrichrihc/stock-agent/internal/agent"
	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/model"
	"github.com/richrichrihc/stock-agent/internal/repository"
	"github.com/richrichrihc/stock-agent/internal/skill"
)

// Router 处理来自 IM 通道的文本消息。
type Router struct {
	repo     *repository.Repository
	agent    *agent.Agent
	market   market.Client
	registry *skill.Registry
}

// New 构造一个 Router。
func New(repo *repository.Repository, ag *agent.Agent, mc market.Client, reg *skill.Registry) *Router {
	return &Router{repo: repo, agent: ag, market: mc, registry: reg}
}

// Handle 解析一条文本消息并返回应答。
//
// 支持的指令（不区分大小写，可省略前置 / ）：
//   help                            // 查看指令
//   list                            // 列出跟踪股票
//   add <code> [name]               // 添加股票
//   remove <code>                   // 移除股票
//   watch on/off <code>             // 开/关注关注
//   analyze <code> [scene]          // 立即分析一只或多只股票
//   skills                          // 列出技能
//   buy <code> <qty> <price>        // 记录买入建仓
//   sell <code>                     // 平仓
//   positions                       // 查看持仓
//   其它一律走 LLM Agent 自然语言路径
func (r *Router) Handle(ctx context.Context, sender, content string, fromGroup bool) string {
	content = strings.TrimSpace(strings.TrimPrefix(content, "/"))
	if content == "" {
		return r.help()
	}
	cmd, rest := splitCmd(content)
	switch strings.ToLower(cmd) {
	case "help", "h", "?":
		return r.help()
	case "list", "ls":
		return r.list(ctx)
	case "add":
		return r.add(ctx, rest)
	case "remove", "rm", "del":
		return r.remove(ctx, rest)
	case "watch":
		return r.setWatch(ctx, rest)
	case "skills":
		return r.skills()
	case "analyze", "ana":
		return r.analyze(ctx, rest)
	case "buy":
		return r.buy(ctx, rest)
	case "sell":
		return r.sell(ctx, rest)
	case "positions", "pos":
		return r.positions(ctx)
	default:
		out, err := r.agent.Ask(ctx, content)
		if err != nil {
			return "Agent 调用失败：" + err.Error()
		}
		return out
	}
}

func splitCmd(s string) (cmd, rest string) {
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx+1:])
}

func (r *Router) help() string {
	return `📈 Stock Agent 指令列表：
- list                         查看跟踪股票
- add <code> [name]            添加股票，例如：add 600519 贵州茅台
- remove <code>                移除股票
- watch on|off <code>          切换关注状态
- analyze <code> [scene]       立即分析，scene 可选：pre_open/open/midday/close
- skills                       查看分析技能
- buy <code> <qty> <price>     记录建仓
- sell <code>                  平仓
- positions                    查看持仓
- 其他自然语言会直接交给 AI Agent
`
}

func (r *Router) list(ctx context.Context) string {
	rows, err := r.repo.ListStocks(ctx, false)
	if err != nil {
		return "查询失败：" + err.Error()
	}
	if len(rows) == 0 {
		return "暂无跟踪股票，使用 `add <code>` 添加。"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("当前跟踪 %d 只：\n", len(rows)))
	for i, s := range rows {
		flag := "👀"
		if !s.Watching {
			flag = "⏸"
		}
		sb.WriteString(fmt.Sprintf("%d. %s %s %s\n", i+1, flag, s.Code, s.Name))
	}
	return sb.String()
}

func (r *Router) add(ctx context.Context, rest string) string {
	args := strings.Fields(rest)
	if len(args) < 1 {
		return "用法：add <code> [name]"
	}
	code, sym, mk, err := market.NormalizeCode(args[0])
	if err != nil {
		return "代码格式错误：" + err.Error()
	}
	name := ""
	if len(args) >= 2 {
		name = strings.Join(args[1:], " ")
	}
	if name == "" {
		if q, err := r.market.Quote(ctx, code); err == nil {
			name = q.Name
		}
	}
	s := &model.Stock{Code: code, Symbol: sym, Market: mk, Name: name, Watching: true}
	if err := r.repo.UpsertStock(ctx, s); err != nil {
		return "保存失败：" + err.Error()
	}
	return fmt.Sprintf("✅ 已加入跟踪：%s %s", code, name)
}

func (r *Router) remove(ctx context.Context, rest string) string {
	code := strings.TrimSpace(rest)
	if code == "" {
		return "用法：remove <code>"
	}
	if err := r.repo.RemoveStock(ctx, code); err != nil {
		return "移除失败：" + err.Error()
	}
	return "🗑 已移除 " + code
}

func (r *Router) setWatch(ctx context.Context, rest string) string {
	args := strings.Fields(rest)
	if len(args) < 2 {
		return "用法：watch on|off <code>"
	}
	state := strings.ToLower(args[0]) == "on"
	if err := r.repo.SetWatching(ctx, args[1], state); err != nil {
		return "操作失败：" + err.Error()
	}
	if state {
		return "▶️ 已开启关注 " + args[1]
	}
	return "⏸ 已暂停关注 " + args[1]
}

func (r *Router) skills() string {
	rows := r.registry.List()
	var sb strings.Builder
	sb.WriteString("可用分析技能：\n")
	for i, s := range rows {
		sb.WriteString(fmt.Sprintf("%d. %s — %s\n", i+1, s.Name(), s.Description()))
	}
	return sb.String()
}

func (r *Router) analyze(ctx context.Context, rest string) string {
	if strings.TrimSpace(rest) == "" {
		return "用法：analyze <code1,code2,...> [scene]"
	}
	parts := strings.Fields(rest)
	scene := "manual"
	codesPart := parts[0]
	if len(parts) >= 2 {
		scene = parts[1]
	}
	codes := []string{}
	for _, c := range strings.Split(codesPart, ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		codes = append(codes, c)
	}
	if len(codes) == 0 {
		return "未识别到股票代码"
	}
	out, err := r.agent.Analyze(ctx, codes, scene)
	if err != nil {
		return "分析失败：" + err.Error()
	}
	return out
}

func (r *Router) buy(ctx context.Context, rest string) string {
	args := strings.Fields(rest)
	if len(args) < 3 {
		return "用法：buy <code> <qty> <price>"
	}
	code, _, _, err := market.NormalizeCode(args[0])
	if err != nil {
		return "代码错误：" + err.Error()
	}
	qty, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil {
		return "数量解析失败"
	}
	price, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		return "价格解析失败"
	}
	stock, err := r.repo.GetStockByCode(ctx, code)
	if err != nil {
		// 自动加入跟踪
		_, sym, mk, _ := market.NormalizeCode(args[0])
		name := ""
		if q, err := r.market.Quote(ctx, code); err == nil {
			name = q.Name
		}
		stock = &model.Stock{Code: code, Symbol: sym, Market: mk, Name: name, Watching: true}
		if err := r.repo.UpsertStock(ctx, stock); err != nil {
			return "建仓前自动入库失败：" + err.Error()
		}
		stock, _ = r.repo.GetStockByCode(ctx, code)
	}
	pos := &model.Position{
		StockID: stock.ID, StockCode: code,
		Quantity: qty, AvgCost: price, PeakPrice: price,
		OpenedAt: time.Now(),
	}
	if err := r.repo.CreatePosition(ctx, pos); err != nil {
		return "建仓失败：" + err.Error()
	}
	return fmt.Sprintf("📥 建仓成功：%s %d 股 @ %.2f", code, qty, price)
}

func (r *Router) sell(ctx context.Context, rest string) string {
	code := strings.TrimSpace(rest)
	if code == "" {
		return "用法：sell <code>"
	}
	code, _, _, err := market.NormalizeCode(code)
	if err != nil {
		return "代码错误：" + err.Error()
	}
	positions, err := r.repo.ListOpenPositions(ctx)
	if err != nil {
		return "查询失败：" + err.Error()
	}
	closed := 0
	for _, p := range positions {
		if p.StockCode == code {
			if err := r.repo.ClosePosition(ctx, p.ID); err == nil {
				closed++
			}
		}
	}
	if closed == 0 {
		return "未找到该股票的未平仓持仓"
	}
	return fmt.Sprintf("📤 已平仓 %d 笔 (%s)", closed, code)
}

func (r *Router) positions(ctx context.Context) string {
	rows, err := r.repo.ListOpenPositions(ctx)
	if err != nil {
		return "查询失败：" + err.Error()
	}
	if len(rows) == 0 {
		return "暂无持仓"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("持仓 %d 笔：\n", len(rows)))
	for i, p := range rows {
		sb.WriteString(fmt.Sprintf("%d. %s 数量=%d 成本=%.2f 高点=%.2f 开仓=%s\n",
			i+1, p.StockCode, p.Quantity, p.AvgCost, p.PeakPrice,
			p.OpenedAt.Format("2006-01-02")))
	}
	return sb.String()
}
