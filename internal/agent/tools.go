// Package agent 基于 Eino 框架封装股票分析 ReAct Agent。
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/model"
	"github.com/richrichrihc/stock-agent/internal/repository"
	"github.com/richrichrihc/stock-agent/internal/skill"
)

// ToolDeps 是 Agent 工具集所需的依赖。
type ToolDeps struct {
	Repo     *repository.Repository
	Market   market.Client
	Registry *skill.Registry
}

// BuildTools 将股票分析能力封装成 Eino Tool 列表，供 LLM 编排。
func BuildTools(deps *ToolDeps) ([]tool.BaseTool, error) {
	tools := []tool.BaseTool{}

	t, err := utils.InferTool[listStocksArgs, listStocksResult](
		"list_tracked_stocks",
		"列出当前 Agent 已经在跟踪的全部 A 股股票。可选地仅返回处于关注状态的股票。",
		makeListStocks(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[fetchQuoteArgs, fetchQuoteResult](
		"get_realtime_quote",
		"获取一只 A 股股票的实时行情快照（价格、涨跌幅、成交量、PE 等）。参数 code 支持 600519/sh600519/600519.SH 等格式。",
		makeFetchQuote(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[klineArgs, klineResult](
		"get_recent_klines",
		"获取一只 A 股股票最近 N 日的日 K 线（前复权），便于做技术面分析。",
		makeFetchKLine(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[skillListArgs, skillListResult](
		"list_skills",
		"列出当前可用的全部股票分析技能（skill）。",
		makeListSkills(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[runSkillArgs, runSkillResult](
		"run_skill",
		"对指定股票运行某个或多个分析技能，返回结构化打分与结论。若未指定 skills，则运行全部技能。",
		makeRunSkill(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[saveAnalysisArgs, saveAnalysisResult](
		"save_analysis",
		"将本次分析结论持久化到数据库，便于回溯。建议在给出最终建议前调用。",
		makeSaveAnalysis(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[recentAnalysisArgs, recentAnalysisResult](
		"get_recent_analysis",
		"查询某只股票最近 N 次的分析历史。",
		makeRecentAnalysis(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	t, err = utils.InferTool[issueSignalArgs, issueSignalResult](
		"issue_trade_signal",
		"发布一个交易信号（buy/sell/take_profit/stop_loss）。后端会落库并推送给用户，谨慎使用。",
		makeIssueSignal(deps),
	)
	if err != nil {
		return nil, err
	}
	tools = append(tools, t)

	return tools, nil
}

// --- list_tracked_stocks ---

type listStocksArgs struct {
	OnlyWatching bool `json:"only_watching" jsonschema:"description=仅返回处于关注状态的股票"`
}

type listStocksResult struct {
	Count  int     `json:"count"`
	Stocks []stockBrief `json:"stocks"`
}

type stockBrief struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Industry string `json:"industry,omitempty"`
	Tags     string `json:"tags,omitempty"`
	Watching bool   `json:"watching"`
}

func makeListStocks(d *ToolDeps) func(context.Context, listStocksArgs) (listStocksResult, error) {
	return func(ctx context.Context, args listStocksArgs) (listStocksResult, error) {
		stocks, err := d.Repo.ListStocks(ctx, args.OnlyWatching)
		if err != nil {
			return listStocksResult{}, err
		}
		out := listStocksResult{Count: len(stocks), Stocks: make([]stockBrief, 0, len(stocks))}
		for _, s := range stocks {
			out.Stocks = append(out.Stocks, stockBrief{
				Code: s.Code, Name: s.Name, Industry: s.Industry,
				Tags: s.Tags, Watching: s.Watching,
			})
		}
		return out, nil
	}
}

// --- get_realtime_quote ---

type fetchQuoteArgs struct {
	Code string `json:"code" jsonschema:"required,description=股票代码 (600519 / sh600519 / 600519.SH)"`
}

type fetchQuoteResult struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	Open         float64 `json:"open"`
	PrevClose    float64 `json:"prev_close"`
	High         float64 `json:"high"`
	Low          float64 `json:"low"`
	ChangePct    float64 `json:"change_pct"`
	Volume       int64   `json:"volume"`
	Turnover     float64 `json:"turnover"`
	TurnoverRate float64 `json:"turnover_rate"`
	PE           float64 `json:"pe"`
	PB           float64 `json:"pb"`
	MarketCap    float64 `json:"market_cap"`
	CapturedAt   string  `json:"captured_at"`
}

func makeFetchQuote(d *ToolDeps) func(context.Context, fetchQuoteArgs) (fetchQuoteResult, error) {
	return func(ctx context.Context, args fetchQuoteArgs) (fetchQuoteResult, error) {
		q, err := d.Market.Quote(ctx, args.Code)
		if err != nil {
			return fetchQuoteResult{}, err
		}
		_ = d.Repo.SaveQuote(ctx, toModelQuote(q))
		return fetchQuoteResult{
			Code: q.Code, Name: q.Name, Price: q.Price, Open: q.Open,
			PrevClose: q.PrevClose, High: q.High, Low: q.Low,
			ChangePct: q.ChangePct, Volume: q.Volume, Turnover: q.Turnover,
			TurnoverRate: q.TurnoverRate, PE: q.PE, PB: q.PB,
			MarketCap: q.MarketCap, CapturedAt: q.CapturedAt.Format(time.RFC3339),
		}, nil
	}
}

func toModelQuote(q *market.Quote) *model.Quote {
	return &model.Quote{
		StockCode: q.Code, Name: q.Name, Price: q.Price, Open: q.Open,
		PrevClose: q.PrevClose, High: q.High, Low: q.Low, Volume: q.Volume,
		Turnover: q.Turnover, ChangePct: q.ChangePct, TurnoverRate: q.TurnoverRate,
		PE: q.PE, PB: q.PB, MarketCap: q.MarketCap,
		BidAsk: q.BidAsk, Capturedat: q.CapturedAt,
	}
}

// --- get_recent_klines ---

type klineArgs struct {
	Code  string `json:"code" jsonschema:"required,description=股票代码"`
	Limit int    `json:"limit" jsonschema:"description=返回最近多少个交易日，默认 60，最大 320"`
}

type klineResult struct {
	Code     string   `json:"code"`
	Count    int      `json:"count"`
	KLines   []klineE `json:"klines"`
	Latest5  []klineE `json:"latest_5"`
}

type klineE struct {
	Date      string  `json:"date"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	Volume    int64   `json:"volume"`
	ChangePct float64 `json:"change_pct"`
}

func makeFetchKLine(d *ToolDeps) func(context.Context, klineArgs) (klineResult, error) {
	return func(ctx context.Context, args klineArgs) (klineResult, error) {
		if args.Limit <= 0 {
			args.Limit = 60
		}
		if args.Limit > 320 {
			args.Limit = 320
		}
		rows, err := d.Market.DailyKLines(ctx, args.Code, args.Limit)
		if err != nil {
			return klineResult{}, err
		}
		out := klineResult{Code: args.Code, Count: len(rows)}
		for _, k := range rows {
			out.KLines = append(out.KLines, klineE{
				Date: k.Date, Open: k.Open, High: k.High, Low: k.Low,
				Close: k.Close, Volume: k.Volume, ChangePct: k.ChangePct,
			})
		}
		if len(out.KLines) > 5 {
			out.Latest5 = out.KLines[len(out.KLines)-5:]
		} else {
			out.Latest5 = out.KLines
		}
		return out, nil
	}
}

// --- list_skills ---

type skillListArgs struct{}

type skillListResult struct {
	Skills []skillBrief `json:"skills"`
}

type skillBrief struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func makeListSkills(d *ToolDeps) func(context.Context, skillListArgs) (skillListResult, error) {
	return func(ctx context.Context, _ skillListArgs) (skillListResult, error) {
		all := d.Registry.List()
		out := skillListResult{Skills: make([]skillBrief, 0, len(all))}
		for _, s := range all {
			out.Skills = append(out.Skills, skillBrief{Name: s.Name(), Description: s.Description()})
		}
		return out, nil
	}
}

// --- run_skill ---

type runSkillArgs struct {
	Code   string   `json:"code" jsonschema:"required,description=股票代码"`
	Skills []string `json:"skills" jsonschema:"description=技能名称列表，留空表示运行全部"`
}

type runSkillResult struct {
	Code    string              `json:"code"`
	Outputs []runSkillOneOutput `json:"outputs"`
	Overall struct {
		Score   float64 `json:"score"`
		Verdict string  `json:"verdict"`
	} `json:"overall"`
}

type runSkillOneOutput struct {
	Skill   string         `json:"skill"`
	Score   float64        `json:"score"`
	Verdict string         `json:"verdict"`
	Summary string         `json:"summary"`
	Data    map[string]any `json:"data,omitempty"`
	Error   string         `json:"error,omitempty"`
}

func makeRunSkill(d *ToolDeps) func(context.Context, runSkillArgs) (runSkillResult, error) {
	return func(ctx context.Context, args runSkillArgs) (runSkillResult, error) {
		stock, err := d.Repo.GetStockByCode(ctx, args.Code)
		if err != nil {
			// 允许在 stock 尚未入库时进行临时分析。
			code, sym, mk, normErr := market.NormalizeCode(args.Code)
			if normErr != nil {
				return runSkillResult{}, normErr
			}
			stock = &model.Stock{Code: code, Symbol: sym, Market: mk}
		}
		quote, err := d.Market.Quote(ctx, stock.Code)
		if err != nil {
			return runSkillResult{}, fmt.Errorf("quote: %w", err)
		}
		klines, err := d.Market.DailyKLines(ctx, stock.Code, 120)
		if err != nil {
			return runSkillResult{}, fmt.Errorf("klines: %w", err)
		}

		in := &skill.Input{Stock: *stock, Quote: quote, KLines: klines}
		var runs []skill.SkillRun
		if len(args.Skills) == 0 {
			runs = d.Registry.RunAll(ctx, in)
		} else {
			for _, name := range args.Skills {
				s, ok := d.Registry.Get(name)
				if !ok {
					runs = append(runs, skill.SkillRun{Name: name, Err: fmt.Errorf("skill not found: %s", name)})
					continue
				}
				out, err := s.Run(ctx, in)
				runs = append(runs, skill.SkillRun{Name: name, Output: out, Err: err})
			}
		}

		result := runSkillResult{Code: stock.Code, Outputs: make([]runSkillOneOutput, 0, len(runs))}
		var (
			sum  float64
			cnt  int
		)
		for _, r := range runs {
			one := runSkillOneOutput{Skill: r.Name}
			if r.Err != nil {
				one.Error = r.Err.Error()
			} else if r.Output != nil {
				one.Score = r.Output.Score
				one.Verdict = string(r.Output.Verdict)
				one.Summary = r.Output.Summary
				one.Data = r.Output.Data
				sum += r.Output.Score
				cnt++
			}
			result.Outputs = append(result.Outputs, one)
		}
		if cnt > 0 {
			result.Overall.Score = sum / float64(cnt)
		}
		result.Overall.Verdict = string(scoreToVerdict(result.Overall.Score))
		return result, nil
	}
}

func scoreToVerdict(s float64) skill.Verdict {
	switch {
	case s >= 60:
		return skill.VerdictStrongBuy
	case s >= 20:
		return skill.VerdictBuy
	case s <= -60:
		return skill.VerdictStrongSell
	case s <= -20:
		return skill.VerdictSell
	default:
		return skill.VerdictHold
	}
}

// --- save_analysis ---

type saveAnalysisArgs struct {
	Code       string  `json:"code" jsonschema:"required,description=股票代码"`
	Scene      string  `json:"scene" jsonschema:"description=场景：pre_open/open/midday/close/realtime/manual"`
	Action     string  `json:"action" jsonschema:"required,description=最终建议: buy/sell/hold/observe"`
	Score      float64 `json:"score" jsonschema:"description=综合评分 -100~100"`
	Confidence float64 `json:"confidence" jsonschema:"description=置信度 0~1"`
	Summary    string  `json:"summary" jsonschema:"required,description=一句话要点(<=80字)"`
	Detail     string  `json:"detail" jsonschema:"description=详细分析,Markdown 可选"`
	Skills     []string `json:"skills_used"`
}

type saveAnalysisResult struct {
	ID uint `json:"id"`
}

func makeSaveAnalysis(d *ToolDeps) func(context.Context, saveAnalysisArgs) (saveAnalysisResult, error) {
	return func(ctx context.Context, args saveAnalysisArgs) (saveAnalysisResult, error) {
		code, _, _, err := market.NormalizeCode(args.Code)
		if err != nil {
			return saveAnalysisResult{}, err
		}
		if args.Scene == "" {
			args.Scene = "manual"
		}
		rec := &model.AnalysisRecord{
			StockCode:   code,
			Scene:       args.Scene,
			Score:       args.Score,
			Action:      args.Action,
			Confidence:  args.Confidence,
			Summary:     args.Summary,
			Detail:      args.Detail,
			SkillsUsed:  strings.Join(args.Skills, ","),
			GeneratedBy: "agent",
			CreatedAt:   time.Now(),
		}
		if err := d.Repo.CreateAnalysis(ctx, rec); err != nil {
			return saveAnalysisResult{}, err
		}
		return saveAnalysisResult{ID: rec.ID}, nil
	}
}

// --- get_recent_analysis ---

type recentAnalysisArgs struct {
	Code  string `json:"code" jsonschema:"required"`
	Limit int    `json:"limit" jsonschema:"description=返回条数，默认 5"`
}

type recentAnalysisResult struct {
	Records []map[string]any `json:"records"`
}

func makeRecentAnalysis(d *ToolDeps) func(context.Context, recentAnalysisArgs) (recentAnalysisResult, error) {
	return func(ctx context.Context, args recentAnalysisArgs) (recentAnalysisResult, error) {
		if args.Limit <= 0 {
			args.Limit = 5
		}
		rows, err := d.Repo.RecentAnalyses(ctx, args.Code, args.Limit)
		if err != nil {
			return recentAnalysisResult{}, err
		}
		out := recentAnalysisResult{Records: make([]map[string]any, 0, len(rows))}
		for _, r := range rows {
			out.Records = append(out.Records, map[string]any{
				"id": r.ID, "scene": r.Scene, "action": r.Action,
				"score": r.Score, "summary": r.Summary,
				"created_at": r.CreatedAt.Format(time.RFC3339),
			})
		}
		return out, nil
	}
}

// --- issue_trade_signal ---

type issueSignalArgs struct {
	Code   string  `json:"code" jsonschema:"required"`
	Type   string  `json:"type" jsonschema:"required,description=buy/sell/take_profit/stop_loss"`
	Price  float64 `json:"price"`
	Reason string  `json:"reason" jsonschema:"required"`
}

type issueSignalResult struct {
	ID uint `json:"id"`
}

func makeIssueSignal(d *ToolDeps) func(context.Context, issueSignalArgs) (issueSignalResult, error) {
	return func(ctx context.Context, args issueSignalArgs) (issueSignalResult, error) {
		code, _, _, err := market.NormalizeCode(args.Code)
		if err != nil {
			return issueSignalResult{}, err
		}
		sig := &model.TradeSignal{
			StockCode: code, Type: args.Type, Price: args.Price,
			Reason: args.Reason, Source: "agent", CreatedAt: time.Now(),
		}
		if err := d.Repo.CreateSignal(ctx, sig); err != nil {
			return issueSignalResult{}, err
		}
		return issueSignalResult{ID: sig.ID}, nil
	}
}

// Json helper used by callers wanting a compact JSON of tool outputs.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("<json error: %v>", err)
	}
	return string(b)
}
