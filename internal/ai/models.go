package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ModelsURL returns the OpenAI-compatible model list URL for BaseURL.
func (c *Client) ModelsURL() string {
	u := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	u = strings.TrimSuffix(u, "/chat/completions")
	return u + "/models"
}

// Models lists the model ids the endpoint offers (GET /models). Not every
// provider implements it; callers should let the user type a name anyway.
func (c *Client) Models(ctx context.Context) ([]string, error) {
	if strings.TrimSpace(c.BaseURL) == "" {
		return nil, fmt.Errorf("请先填写接口地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ModelsURL(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if k := strings.TrimSpace(c.APIKey); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型列表失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct { // Ollama-style fallback
			Name string `json:"name"`
		} `json:"models"`
		Error *apiError `json:"error"`
	}
	jerr := json.Unmarshal(body, &out)
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if jerr == nil && out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		if len([]rune(msg)) > 200 {
			msg = string([]rune(msg)[:200]) + "…"
		}
		switch resp.StatusCode {
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return nil, fmt.Errorf("该服务商不提供模型列表，请手动填写模型名")
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, fmt.Errorf("API Key 无效或没有权限（HTTP %d）: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("获取模型列表失败（HTTP %d）: %s", resp.StatusCode, msg)
	}
	if jerr != nil {
		return nil, fmt.Errorf("模型列表格式无法识别，请手动填写模型名")
	}
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, m := range out.Data {
		add(m.ID)
	}
	for _, m := range out.Models {
		add(m.Name)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("没有获取到可用模型，请手动填写模型名")
	}
	sort.Strings(ids)
	return ids, nil
}
