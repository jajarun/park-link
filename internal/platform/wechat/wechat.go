package wechat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// UserInfo is the subset of a WeChat user's profile we need.
type UserInfo struct {
	OpenID    string
	UnionID   string
	Nickname  string
	AvatarURL string
}

// Client exchanges a 公众号网页授权 OAuth code for the user's profile.
type Client interface {
	ExchangeCode(ctx context.Context, code string) (*UserInfo, error)
}

// --- Stub (dev / test) ---

type StubClient struct{}

func NewStubClient() *StubClient { return &StubClient{} }

func (StubClient) ExchangeCode(_ context.Context, code string) (*UserInfo, error) {
	if code == "" {
		return nil, fmt.Errorf("empty code")
	}
	return &UserInfo{
		OpenID:    "stub-openid-" + code,
		UnionID:   "",
		Nickname:  "测试用户" + code,
		AvatarURL: "",
	}, nil
}

// --- HTTP (prod) ---

type HTTPClient struct {
	appID, appSecret string
	http             *http.Client
}

func NewHTTPClient(appID, appSecret string) *HTTPClient {
	return &HTTPClient{appID: appID, appSecret: appSecret, http: &http.Client{Timeout: 8 * time.Second}}
}

func (c *HTTPClient) ExchangeCode(ctx context.Context, code string) (*UserInfo, error) {
	if code == "" {
		return nil, fmt.Errorf("empty code")
	}
	// 1. code -> access_token + openid
	tokURL := "https://api.weixin.qq.com/sns/oauth2/access_token?appid=" + url.QueryEscape(c.appID) +
		"&secret=" + url.QueryEscape(c.appSecret) + "&code=" + url.QueryEscape(code) + "&grant_type=authorization_code"
	var tok struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		UnionID     string `json:"unionid"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, tokURL, &tok); err != nil {
		return nil, err
	}
	if tok.ErrCode != 0 {
		return nil, fmt.Errorf("wechat oauth2 token error %d: %s", tok.ErrCode, tok.ErrMsg)
	}
	// 2. access_token + openid -> userinfo
	infoURL := "https://api.weixin.qq.com/sns/userinfo?access_token=" + url.QueryEscape(tok.AccessToken) +
		"&openid=" + url.QueryEscape(tok.OpenID) + "&lang=zh_CN"
	var info struct {
		Nickname   string `json:"nickname"`
		HeadImgURL string `json:"headimgurl"`
		UnionID    string `json:"unionid"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, infoURL, &info); err != nil {
		return nil, err
	}
	if info.ErrCode != 0 {
		return nil, fmt.Errorf("wechat userinfo error %d: %s", info.ErrCode, info.ErrMsg)
	}
	unionID := tok.UnionID
	if unionID == "" {
		unionID = info.UnionID
	}
	return &UserInfo{OpenID: tok.OpenID, UnionID: unionID, Nickname: info.Nickname, AvatarURL: info.HeadImgURL}, nil
}

func (c *HTTPClient) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}
