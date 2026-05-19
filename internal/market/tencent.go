package market

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// 腾讯财经 API 的接口示例：
//   http://qt.gtimg.cn/q=sh600519,sz000001
//   响应：v_sh600519="1~贵州茅台~600519~1680.00~1700.00~1690.00~...~";
//
// 腾讯财经日 K 线 JSON：
//   http://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=sh600519,day,,,320,qfq

const (
	tencentRealtimeURL = "http://qt.gtimg.cn/q="
	tencentKLineURL    = "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get"
)

// TencentClient 实现基于腾讯财经免费接口的行情数据采集。
type TencentClient struct {
	httpClient *http.Client
}

// NewTencentClient 构造 TencentClient。
func NewTencentClient(timeout time.Duration) *TencentClient {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &TencentClient{httpClient: &http.Client{Timeout: timeout}}
}

// Name 实现 Client。
func (c *TencentClient) Name() string { return "tencent" }

// Quote 获取一只股票的实时行情。
func (c *TencentClient) Quote(ctx context.Context, code string) (*Quote, error) {
	res, err := c.BatchQuote(ctx, []string{code})
	if err != nil {
		return nil, err
	}
	normalized, _, _, err := NormalizeCode(code)
	if err != nil {
		return nil, err
	}
	q, ok := res[normalized]
	if !ok || q == nil {
		return nil, fmt.Errorf("no quote for %s", code)
	}
	return q, nil
}

// BatchQuote 批量获取行情。
func (c *TencentClient) BatchQuote(ctx context.Context, codes []string) (map[string]*Quote, error) {
	if len(codes) == 0 {
		return map[string]*Quote{}, nil
	}
	normalized := make([]string, 0, len(codes))
	for _, raw := range codes {
		n, _, _, err := NormalizeCode(raw)
		if err != nil {
			continue
		}
		normalized = append(normalized, n)
	}
	if len(normalized) == 0 {
		return nil, errors.New("no valid codes")
	}

	url := tencentRealtimeURL + strings.Join(normalized, ",")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", "https://stockapp.finance.qq.com/")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tencent realtime http %d", resp.StatusCode)
	}

	// 腾讯接口返回 GB2312/GBK 编码的 JS 文本。
	gbkReader := transform.NewReader(resp.Body, simplifiedchinese.GBK.NewDecoder())
	body, err := io.ReadAll(gbkReader)
	if err != nil {
		return nil, err
	}

	result := make(map[string]*Quote, len(normalized))
	for _, line := range strings.Split(string(body), ";") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		q, err := parseTencentRealtimeLine(line)
		if err != nil || q == nil {
			continue
		}
		result[q.Code] = q
	}
	return result, nil
}

// parseTencentRealtimeLine 解析单行返回，形如：
//   v_sh600519="1~贵州茅台~600519~1680.00~1700.00~1690.00~..."
func parseTencentRealtimeLine(line string) (*Quote, error) {
	eq := strings.Index(line, "=")
	if eq <= 0 {
		return nil, errors.New("invalid line")
	}
	prefix := strings.TrimSpace(line[:eq])
	if !strings.HasPrefix(prefix, "v_") {
		return nil, errors.New("invalid prefix")
	}
	code := strings.TrimPrefix(prefix, "v_")
	payload := strings.TrimSpace(line[eq+1:])
	payload = strings.Trim(payload, "\"")
	fields := strings.Split(payload, "~")
	if len(fields) < 40 {
		return nil, fmt.Errorf("not enough fields: %d", len(fields))
	}

	parseF := func(idx int) float64 {
		if idx < 0 || idx >= len(fields) {
			return 0
		}
		v, _ := strconv.ParseFloat(fields[idx], 64)
		return v
	}
	parseI := func(idx int) int64 {
		if idx < 0 || idx >= len(fields) {
			return 0
		}
		v, _ := strconv.ParseInt(fields[idx], 10, 64)
		return v
	}

	// 字段索引参考公开整理：
	// 1:名称 2:代码 3:当前价 4:昨收 5:开盘 6:成交量(手) 7:外盘 8:内盘
	// 9~18: 五档买卖
	// 30: 时间(yyyymmddHHMMSS)
	// 31: 涨跌额 32: 涨跌幅 33: 最高 34: 最低
	// 36: 成交量 37: 成交额(万元) 38: 换手率 39: 市盈率
	// 45: 总市值(亿) 46: 流通市值(亿)
	name := fields[1]
	symbol := fields[2]
	price := parseF(3)
	prevClose := parseF(4)
	open := parseF(5)
	volume := parseI(6)
	high := parseF(33)
	low := parseF(34)
	changePct := parseF(32)
	turnover := parseF(37) * 10000 // 万元 -> 元
	turnoverRate := parseF(38)
	pe := parseF(39)
	pb := parseF(46)
	marketCap := parseF(45)

	bidAsk := strings.Join(fields[9:19], "|")

	captured := time.Now()
	if len(fields) > 30 && len(fields[30]) >= 14 {
		if t, err := time.ParseInLocation("20060102150405", fields[30], time.Local); err == nil {
			captured = t
		}
	}

	_, _, mkt, _ := NormalizeCode(code)
	return &Quote{
		Code:         code,
		Symbol:       symbol,
		Name:         name,
		Market:       mkt,
		Price:        price,
		Open:         open,
		PrevClose:    prevClose,
		High:         high,
		Low:          low,
		Volume:       volume,
		Turnover:     turnover,
		ChangePct:    changePct,
		TurnoverRate: turnoverRate,
		PE:           pe,
		PB:           pb,
		MarketCap:    marketCap,
		BidAsk:       bidAsk,
		CapturedAt:   captured,
	}, nil
}
