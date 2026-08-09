// Package wechat 封装微信开放平台 API 调用(jscode2session / 服务端 access_token)。
package wechat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"hydrogen-drink/water-server/internal/pkg/config"
)

// Client 微信开放平台客户端 (code2session 换 openid)
type Client struct {
	cfg config.WechatConfig
	hc  *http.Client
}

// New 构造微信客户端, 内置 10s 超时的 http.Client
func New(cfg config.WechatConfig) *Client {
	return &Client{
		cfg: cfg,
		hc:  &http.Client{Timeout: 10 * time.Second},
	}
}

// SessionResp jscode2session 返回结构, ErrCode 非 0 表示业务错误
type SessionResp struct {
	Openid     string `json:"openid"`
	SessionKey string `json:"session_key"`
	Unionid    string `json:"unionid"`
	ErrCode    int    `json:"errcode"`
	ErrMsg     string `json:"errmsg"`
}

// Code2Session 小程序 code 换 openid
func (c *Client) Code2Session(ctx context.Context, code string) (*SessionResp, error) {
	url := fmt.Sprintf("https://api.weixin.qq.com/sns/jscode2session?appid=%s&secret=%s&js_code=%s&grant_type=authorization_code",
		c.cfg.Appid, c.cfg.Secret, code)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("wx request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var r SessionResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	// 微信业务层错误码非 0 视为失败(如 code 失效)
	if r.ErrCode != 0 {
		return nil, fmt.Errorf("wx code2session err: %d %s", r.ErrCode, r.ErrMsg)
	}
	return &r, nil
}

// AccessTokenResp 服务端 access_token 拉取响应
type AccessTokenResp struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
}

// GetAccessToken 服务端 access_token (建议缓存到 redis, 这里只做拉取)
func (c *Client) GetAccessToken(ctx context.Context) (string, error) {
	url := fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s",
		c.cfg.Appid, c.cfg.Secret)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var r AccessTokenResp
	if err := json.Unmarshal(body, &r); err != nil {
		return "", err
	}
	if r.ErrCode != 0 {
		return "", fmt.Errorf("wx token err: %d %s", r.ErrCode, r.ErrMsg)
	}
	return r.AccessToken, nil
}
