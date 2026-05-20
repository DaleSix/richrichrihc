package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// DailyKLines 获取最近 n 个交易日的日 K 线（前复权）。
func (c *TencentClient) DailyKLines(ctx context.Context, code string, n int) ([]KLine, error) {
	normalized, _, _, err := NormalizeCode(code)
	if err != nil {
		return nil, err
	}
	if n <= 0 {
		n = 60
	}
	if n > 800 {
		n = 800
	}

	params := url.Values{}
	params.Set("param", fmt.Sprintf("%s,day,,,%d,qfq", normalized, n))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tencentKLineURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tencent kline http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		Code int                        `json:"code"`
		Msg  string                     `json:"msg"`
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode kline: %w", err)
	}
	if envelope.Code != 0 {
		return nil, fmt.Errorf("tencent kline error: %s", envelope.Msg)
	}
	stockRaw, ok := envelope.Data[normalized]
	if !ok {
		return nil, fmt.Errorf("no kline data for %s", normalized)
	}
	var stockObj map[string]json.RawMessage
	if err := json.Unmarshal(stockRaw, &stockObj); err != nil {
		return nil, err
	}
	rawDay, ok := stockObj["qfqday"]
	if !ok {
		rawDay = stockObj["day"]
	}
	if len(rawDay) == 0 {
		return nil, fmt.Errorf("no day kline data")
	}

	var rows [][]any
	if err := json.Unmarshal(rawDay, &rows); err != nil {
		return nil, err
	}

	result := make([]KLine, 0, len(rows))
	for _, r := range rows {
		if len(r) < 6 {
			continue
		}
		date, _ := r[0].(string)
		open := toFloat(r[1])
		closeP := toFloat(r[2])
		high := toFloat(r[3])
		low := toFloat(r[4])
		volume := int64(toFloat(r[5]))
		var changePct float64
		if len(r) >= 8 {
			changePct = toFloat(r[7])
		}
		result = append(result, KLine{
			Date:      date,
			Open:      open,
			High:      high,
			Low:       low,
			Close:     closeP,
			Volume:    volume,
			ChangePct: changePct,
		})
	}
	return result, nil
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	case json.Number:
		f, _ := t.Float64()
		return f
	}
	return 0
}
