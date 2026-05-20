package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"

	openaimodel "github.com/cloudwego/eino-ext/components/model/openai"

	"github.com/richrichrihc/stock-agent/internal/config"
	"github.com/richrichrihc/stock-agent/internal/repository"
)

// SystemPrompt 为股票分析 Agent 的系统提示词。
const SystemPrompt = `你是一名资深的中国 A 股投资分析师，擅长综合技术面、估值面、资金面与风险评估，
为用户提供严谨、可执行的投资建议。

工作原则：
1. 必须基于工具返回的真实数据进行分析，禁止编造行情或财务指标。
2. 决策流程优先：list_skills → run_skill 全套 → 必要时 get_recent_klines/get_realtime_quote 补充 → 给出结论。
3. 对每只股票必须输出：综合评分(-100~100)、行动建议(buy/sell/hold/observe)、关键支撑/压力位、止盈止损建议、风险提示。
4. 若涉及交易动作（如止盈、止损），请使用 issue_trade_signal 工具落地。
5. 重要分析请通过 save_analysis 工具持久化，scene 字段如实填写。
6. 输出语言：简体中文；结构清晰、要点突出，避免空洞泛泛。
7. 严守合规：所有建议为研究参考，最终决策由用户负责。`

// Agent 包装 Eino ReAct Agent，提供面向业务的便捷方法。
type Agent struct {
	react *react.Agent
	repo  *repository.Repository
}

// New 构造一个股票分析 Agent。
func New(ctx context.Context, cfg config.LLMConfig, deps *ToolDeps) (*Agent, error) {
	if deps == nil || deps.Repo == nil || deps.Market == nil || deps.Registry == nil {
		return nil, errors.New("agent deps incomplete")
	}

	modelCfg := &openaimodel.ChatModelConfig{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		Timeout: cfg.LLMTimeout(),
	}
	if cfg.Temperature != nil {
		modelCfg.Temperature = cfg.Temperature
	}

	chatModel, err := openaimodel.NewChatModel(ctx, modelCfg)
	if err != nil {
		return nil, fmt.Errorf("init chat model: %w", err)
	}

	tools, err := BuildTools(deps)
	if err != nil {
		return nil, fmt.Errorf("build tools: %w", err)
	}

	var toolModel model.ToolCallingChatModel = chatModel
	r, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: toolModel,
		ToolsConfig: compose.ToolsNodeConfig{
			Tools: tools,
		},
		MessageModifier: react.NewPersonaModifier(SystemPrompt),
		MaxStep:         cfg.MaxStep,
	})
	if err != nil {
		return nil, fmt.Errorf("init react agent: %w", err)
	}

	return &Agent{react: r, repo: deps.Repo}, nil
}

// Ask 接收用户自然语言提问，返回最终回答文本。
func (a *Agent) Ask(ctx context.Context, prompt string) (string, error) {
	msg, err := a.react.Generate(ctx, []*schema.Message{schema.UserMessage(prompt)})
	if err != nil {
		return "", err
	}
	if msg == nil {
		return "", errors.New("empty response")
	}
	return msg.Content, nil
}

// Analyze 针对一只或多只股票生成结构化分析报告（中文 Markdown）。
//
// scene 可填 pre_open / open / midday / close / realtime / manual。
func (a *Agent) Analyze(ctx context.Context, codes []string, scene string) (string, error) {
	if len(codes) == 0 {
		return "", errors.New("no stock codes")
	}
	if scene == "" {
		scene = "manual"
	}
	prompt := buildAnalyzePrompt(codes, scene)
	return a.Ask(ctx, prompt)
}

func buildAnalyzePrompt(codes []string, scene string) string {
	scenes := map[string]string{
		"pre_open":  "盘前分析（09:15-09:30）",
		"open":      "开盘判定（09:30-09:45）",
		"midday":    "午盘小结",
		"close":     "收盘复盘",
		"realtime":  "实时盯盘",
		"manual":    "用户即时分析",
	}
	sceneText := scenes[scene]
	if sceneText == "" {
		sceneText = scene
	}
	codeList := ""
	for i, c := range codes {
		if i > 0 {
			codeList += ", "
		}
		codeList += c
	}
	return fmt.Sprintf(`请对以下 A 股股票进行 [%s] 分析，今日日期 %s：
股票列表：%s

请依次：
1. 调用 run_skill 对每只股票执行全部技能；
2. 综合各项打分，输出每只股票的：综合评分、行动建议、关键价位（支撑/压力）、止盈止损线、风险提示；
3. 通过 save_analysis 将每只股票的结论入库（scene="%s"）；
4. 给出可执行的操作建议清单（中文 Markdown 表格）。`,
		sceneText, time.Now().Format("2006-01-02"), codeList, scene)
}

// Repo 暴露 Agent 使用的仓库实例，方便上层在调度任务中复用。
func (a *Agent) Repo() *repository.Repository { return a.repo }
