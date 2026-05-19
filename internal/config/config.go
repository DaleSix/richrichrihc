// Package config 提供应用全局配置的加载与访问能力。
//
// 配置支持 YAML 文件 + 环境变量替换（${VAR} 占位符），便于在
// 本地开发与生产部署之间切换。
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是应用的全局配置结构。
type Config struct {
	App      AppConfig      `yaml:"app"`
	Database DatabaseConfig `yaml:"database"`
	LLM      LLMConfig      `yaml:"llm"`
	Market   MarketConfig   `yaml:"market"`
	Risk     RiskConfig     `yaml:"risk"`
	Schedule ScheduleConfig `yaml:"schedule"`
	WeChat   WeChatConfig   `yaml:"wechat"`
}

type AppConfig struct {
	Name     string `yaml:"name"`
	Timezone string `yaml:"timezone"`
	LogLevel string `yaml:"log_level"`
}

type DatabaseConfig struct {
	Driver string `yaml:"driver"`
	DSN    string `yaml:"dsn"`
	LogSQL bool   `yaml:"log_sql"`
}

type LLMConfig struct {
	BaseURL        string  `yaml:"base_url"`
	APIKey         string  `yaml:"api_key"`
	Model          string  `yaml:"model"`
	Temperature    float32 `yaml:"temperature"`
	TimeoutSeconds int     `yaml:"timeout_seconds"`
	MaxStep        int     `yaml:"max_step"`
}

type MarketConfig struct {
	Provider                string `yaml:"provider"`
	RequestTimeoutSeconds   int    `yaml:"request_timeout_seconds"`
	RealtimeIntervalSeconds int    `yaml:"realtime_interval_seconds"`
	TradingOnly             bool   `yaml:"trading_only"`
}

type RiskConfig struct {
	StopLossPct      float64 `yaml:"stop_loss_pct"`
	TakeProfitPct    float64 `yaml:"take_profit_pct"`
	MaxPositionPct   float64 `yaml:"max_position_pct"`
	TrailingStopPct  float64 `yaml:"trailing_stop_pct"`
}

type ScheduleConfig struct {
	PreOpenAnalyze string `yaml:"pre_open_analyze"`
	OpenCheck      string `yaml:"open_check"`
	MiddayReview   string `yaml:"midday_review"`
	CloseReview    string `yaml:"close_review"`
	DailySummary   string `yaml:"daily_summary"`
}

type WeChatConfig struct {
	Mode       string             `yaml:"mode"`
	WebhookURL string             `yaml:"webhook_url"`
	Personal   PersonalWeChat     `yaml:"personal"`
	Notify     WeChatNotifyTarget `yaml:"notify"`
}

type PersonalWeChat struct {
	HotLoginFile   string   `yaml:"hot_login_file"`
	ListenGroups   []string `yaml:"listen_groups"`
	ListenFriends  []string `yaml:"listen_friends"`
}

type WeChatNotifyTarget struct {
	Groups []string `yaml:"groups"`
	Users  []string `yaml:"users"`
}

// HTTPTimeout 返回市场数据 HTTP 超时时长。
func (m MarketConfig) HTTPTimeout() time.Duration {
	if m.RequestTimeoutSeconds <= 0 {
		return 5 * time.Second
	}
	return time.Duration(m.RequestTimeoutSeconds) * time.Second
}

// RealtimeInterval 返回实时盯盘间隔，最小 5 秒以避免被限频。
func (m MarketConfig) RealtimeInterval() time.Duration {
	if m.RealtimeIntervalSeconds < 5 {
		return 15 * time.Second
	}
	return time.Duration(m.RealtimeIntervalSeconds) * time.Second
}

// LLMTimeout 返回 LLM 请求超时时长。
func (l LLMConfig) LLMTimeout() time.Duration {
	if l.TimeoutSeconds <= 0 {
		return 60 * time.Second
	}
	return time.Duration(l.TimeoutSeconds) * time.Second
}

var envPlaceholder = regexp.MustCompile(`\$\{([A-Z0-9_]+)\}`)

// Load 从指定路径读取 YAML 配置，并完成环境变量替换与默认值填充。
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	expanded := envPlaceholder.ReplaceAllStringFunc(string(raw), func(m string) string {
		key := strings.TrimSuffix(strings.TrimPrefix(m, "${"), "}")
		return os.Getenv(key)
	})

	cfg := &Config{}
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}

	applyDefaults(cfg)
	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func applyDefaults(c *Config) {
	if c.App.Name == "" {
		c.App.Name = "stock-agent"
	}
	if c.App.Timezone == "" {
		c.App.Timezone = "Asia/Shanghai"
	}
	if c.App.LogLevel == "" {
		c.App.LogLevel = "info"
	}
	if c.Database.Driver == "" {
		c.Database.Driver = "sqlite"
	}
	if c.Database.DSN == "" {
		c.Database.DSN = "data/stock.db"
	}
	if c.LLM.Model == "" {
		c.LLM.Model = "deepseek-chat"
	}
	if c.LLM.MaxStep <= 0 {
		c.LLM.MaxStep = 12
	}
	if c.Market.Provider == "" {
		c.Market.Provider = "tencent"
	}
	if c.Risk.StopLossPct == 0 {
		c.Risk.StopLossPct = -7.0
	}
	if c.Risk.TakeProfitPct == 0 {
		c.Risk.TakeProfitPct = 15.0
	}
	if c.Risk.TrailingStopPct == 0 {
		c.Risk.TrailingStopPct = 5.0
	}
	if c.WeChat.Mode == "" {
		c.WeChat.Mode = "none"
	}
}

func validate(c *Config) error {
	if c.LLM.APIKey == "" {
		return errors.New("config.llm.api_key 不能为空 (可通过 LLM_API_KEY 环境变量注入)")
	}
	if c.LLM.BaseURL == "" {
		return errors.New("config.llm.base_url 不能为空")
	}
	return nil
}
