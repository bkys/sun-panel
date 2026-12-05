package mijia

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"sun-panel/global"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	serviceLoginURL = "https://account.xiaomi.com/pass/serviceLogin?_json=true&sid=mijia&_locale=zh_CN"
	loginURLBase    = "https://account.xiaomi.com/longPolling/loginUrl"
	authFileName    = "mijia_auth.json"
	authExpireDays  = 30
)

var ErrNotLoggedIn = errors.New("米家账号未登录")

// AuthData 米家登录凭证。
type AuthData struct {
	SSecurity    string `json:"ssecurity"`
	UserID       string `json:"userId"`
	CUserID      string `json:"cUserId"`
	ServiceToken string `json:"serviceToken"`
	PassToken    string `json:"passToken"`
	DeviceID     string `json:"deviceId"`
	UA           string `json:"ua"`
	PassO        string `json:"pass_o"`
	ExpireTime   int64  `json:"expireTime"`
}

// FlexString 兼容小米接口里字符串 / 数字混用的字段。
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if len(s) == 0 || s == "null" {
		*f = ""
		return nil
	}
	if s[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = FlexString(v)
		return nil
	}
	*f = FlexString(s)
	return nil
}

func (f FlexString) String() string { return string(f) }

// Manager 单账号米家凭证与客户端管理。
type Manager struct {
	mu        sync.RWMutex
	loaded    bool
	auth      AuthData
	refreshMu sync.Mutex
}

var defaultManager = &Manager{}

func DefaultManager() *Manager { return defaultManager }

func authFilePath() string {
	confDir := "./conf"
	if global.Config != nil && global.Config.FileName != "" {
		confDir = filepath.Dir(global.Config.FileName)
	}
	return filepath.Join(confDir, authFileName)
}

func (m *Manager) ensureLoaded() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
}

func (m *Manager) loadLocked() {
	if m.loaded {
		return
	}
	m.loaded = true

	if b, err := os.ReadFile(authFilePath()); err == nil {
		_ = json.Unmarshal(b, &m.auth)
	}

	dirty := false
	if m.auth.DeviceID == "" {
		m.auth.DeviceID = randomBase64URL(16)
		dirty = true
	}
	if m.auth.PassO == "" {
		m.auth.PassO = randomHex(16)
		dirty = true
	}
	if m.auth.UA == "" {
		m.auth.UA = buildUA(m.auth.PassO)
		dirty = true
	}
	if dirty {
		m.saveLocked()
	}
}

func (m *Manager) saveLocked() {
	p := authFilePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(m.auth, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, b, 0o600)
	_ = os.Chmod(p, 0o600)
}

// requestAuth 返回可直接用于请求的凭证副本（确保设备标识、UA 已生成）。
func (m *Manager) requestAuth() AuthData {
	m.ensureLoaded()
	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := false
	if m.auth.DeviceID == "" {
		m.auth.DeviceID = randomBase64URL(16)
		dirty = true
	}
	if m.auth.PassO == "" {
		m.auth.PassO = randomHex(16)
		dirty = true
	}
	if m.auth.UA == "" {
		m.auth.UA = buildUA(m.auth.PassO)
		dirty = true
	}
	if dirty {
		m.saveLocked()
	}
	return m.auth
}

// AccountStatus 账号状态（不含任何 token）。
type AccountStatus struct {
	LoggedIn      bool   `json:"loggedIn"`
	CanQuickLogin bool   `json:"canQuickLogin"`
	UserID        string `json:"userId"`
	ExpireTime    int64  `json:"expireTime"`
}

func (m *Manager) Status() AccountStatus {
	a := m.requestAuth()
	loggedIn := a.ServiceToken != "" && a.SSecurity != "" &&
		(a.ExpireTime == 0 || time.Now().UnixMilli() < a.ExpireTime)
	return AccountStatus{
		LoggedIn:      loggedIn,
		CanQuickLogin: a.PassToken != "",
		UserID:        a.UserID,
		ExpireTime:    a.ExpireTime,
	}
}

// Client 返回已登录的米家客户端；会话过期且存在 passToken 时自动续期。
func (m *Manager) Client() (*Client, error) {
	a := m.requestAuth()
	if a.ServiceToken == "" || a.SSecurity == "" {
		if a.PassToken == "" {
			return nil, ErrNotLoggedIn
		}
		if err := m.Refresh(); err != nil {
			return nil, err
		}
		a = m.requestAuth()
	} else if a.ExpireTime > 0 && time.Now().UnixMilli() >= a.ExpireTime {
		if err := m.Refresh(); err != nil {
			return nil, err
		}
		a = m.requestAuth()
	}
	if a.ServiceToken == "" || a.SSecurity == "" {
		return nil, ErrNotLoggedIn
	}
	return NewClient(a), nil
}

// Logout 清除会话凭证，保留 passToken 供下次免扫码续期。
func (m *Manager) Logout() {
	m.ensureLoaded()
	m.mu.Lock()
	m.auth.ServiceToken = ""
	m.auth.SSecurity = ""
	m.auth.ExpireTime = 0
	m.saveLocked()
	m.mu.Unlock()
	ClearSpecCache()
}

type loginResp struct {
	Code        int        `json:"code"`
	Description string     `json:"description"`
	Location    string     `json:"location"`
	SSecurity   string     `json:"ssecurity"`
	UserID      FlexString `json:"userId"`
	CUserID     FlexString `json:"cUserId"`
	PassToken   FlexString `json:"passToken"`
	LoginURL    string     `json:"loginUrl"`
	LP          string     `json:"lp"`
}

func noRedirect(req *http.Request, via []*http.Request) error {
	return http.ErrUseLastResponse
}

func newPassportClient(withJar bool) *http.Client {
	var jar http.CookieJar
	if withJar {
		jar, _ = cookiejar.New(nil)
	}
	return &http.Client{Jar: jar, CheckRedirect: noRedirect}
}

func setPassportHeaders(req *http.Request, a AuthData) {
	ua := a.UA
	if ua == "" {
		ua = buildUA(a.PassO)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Cookie", fmt.Sprintf(
		"deviceId=%s;pass_o=%s;passToken=%s;userId=%s;cUserId=%s;uLocale=zh_CN;",
		a.DeviceID, a.PassO, a.PassToken, a.UserID, a.CUserID))
}

func httpGet(ctx context.Context, client *http.Client, rawURL string, a AuthData) ([]byte, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	setPassportHeaders(req, a)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp, err
	}
	return body, resp, nil
}

func parseLoginBody(body []byte) (*loginResp, error) {
	text := strings.ReplaceAll(string(body), "&&&START&&&", "")
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("小米账号接口返回为空")
	}
	var r loginResp
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return nil, fmt.Errorf("解析小米账号响应失败: %w", err)
	}
	return &r, nil
}

type qrSession struct {
	mu        sync.Mutex
	id        string
	status    string // pending / success / failed
	message   string
	loginURL  string
	qrImage   string
	lp        string
	createdAt time.Time
	cancel    context.CancelFunc
}

var qrSessions sync.Map

func (s *qrSession) set(status, message string) {
	s.mu.Lock()
	s.status = status
	s.message = message
	s.mu.Unlock()
}

func (s *qrSession) snapshot() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, s.message
}

// StartQR 发起扫码登录：返回会话 ID 与二维码图片（data URL）。
func (m *Manager) StartQR() (string, string, error) {
	m.cleanExpiredQRSessions()

	a := m.requestAuth()
	client := newPassportClient(true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	body, _, err := httpGet(ctx, client, serviceLoginURL, a)
	if err != nil {
		return "", "", fmt.Errorf("请求小米登录页失败: %w", err)
	}
	first, err := parseLoginBody(body)
	if err != nil {
		return "", "", err
	}
	// 注意：serviceLogin 在未登录时通常返回 code=70016，但仍会给出可用 location，
	// 扫码流程只需要 location，不能据此判定失败。
	if first.Location == "" {
		return "", "", fmt.Errorf("小米登录页未返回 location（code=%d %s）", first.Code, first.Description)
	}

	locURL, err := url.Parse(first.Location)
	if err != nil {
		return "", "", fmt.Errorf("解析登录地址失败: %w", err)
	}
	query := locURL.Query()

	var sb strings.Builder
	sb.WriteString(loginURLBase)
	sb.WriteString("?")
	for k, values := range query {
		for _, v := range values {
			sb.WriteString(url.QueryEscape(k))
			sb.WriteString("=")
			sb.WriteString(url.QueryEscape(v))
			sb.WriteString("&")
		}
	}
	sb.WriteString("theme=&bizDeviceType=&_hasLogo=false&_qrsize=240&_dc=")
	sb.WriteString(strconv.FormatInt(time.Now().UnixMilli(), 10))

	body2, _, err := httpGet(ctx, client, sb.String(), a)
	if err != nil {
		return "", "", fmt.Errorf("获取登录二维码失败: %w", err)
	}
	second, err := parseLoginBody(body2)
	if err != nil {
		return "", "", err
	}
	if second.Code != 0 {
		return "", "", fmt.Errorf("获取二维码返回 code=%d %s", second.Code, second.Description)
	}
	if second.LoginURL == "" || second.LP == "" {
		return "", "", errors.New("二维码接口未返回 loginUrl/lp")
	}

	png, err := qrcode.Encode(second.LoginURL, qrcode.Medium, 320)
	if err != nil {
		return "", "", fmt.Errorf("生成二维码图片失败: %w", err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)

	sessionCtx, sessionCancel := context.WithCancel(context.Background())
	s := &qrSession{
		id:        randomHex(16),
		status:    "pending",
		loginURL:  second.LoginURL,
		lp:        second.LP,
		qrImage:   dataURL,
		createdAt: time.Now(),
		cancel:    sessionCancel,
	}
	qrSessions.Store(s.id, s)
	go m.waitForScan(sessionCtx, s, a, client)

	return s.id, dataURL, nil
}

func (m *Manager) cleanExpiredQRSessions() {
	qrSessions.Range(func(k, v interface{}) bool {
		s, ok := v.(*qrSession)
		if !ok {
			qrSessions.Delete(k)
			return true
		}
		if time.Since(s.createdAt) > 10*time.Minute {
			if s.cancel != nil {
				s.cancel()
			}
			qrSessions.Delete(k)
		}
		return true
	})
}

func (m *Manager) waitForScan(parent context.Context, s *qrSession, a AuthData, client *http.Client) {
	defer func() {
		if s.cancel != nil {
			s.cancel()
		}
	}()

	ctx, cancel := context.WithTimeout(parent, 130*time.Second)
	defer cancel()

	body, _, err := httpGet(ctx, client, s.lp, a)
	if err != nil {
		s.set("failed", "等待扫码超时或已取消")
		return
	}
	lpResp, err := parseLoginBody(body)
	if err != nil {
		s.set("failed", err.Error())
		return
	}
	if lpResp.Code != 0 {
		s.set("failed", fmt.Sprintf("扫码返回 code=%d %s", lpResp.Code, lpResp.Description))
		return
	}
	if lpResp.Location == "" {
		s.set("failed", "扫码成功但未返回回调地址")
		return
	}

	cbBody, cbResp, err := httpGet(ctx, client, lpResp.Location, a)
	_ = cbBody
	if err != nil {
		s.set("failed", "获取 serviceToken 失败: "+err.Error())
		return
	}

	serviceToken := ""
	if cbResp != nil {
		for _, ck := range cbResp.Cookies() {
			if ck.Name == "serviceToken" {
				serviceToken = ck.Value
			}
		}
	}
	if serviceToken == "" {
		s.set("failed", "登录回调未下发 serviceToken")
		return
	}

	m.mu.Lock()
	m.auth.SSecurity = lpResp.SSecurity
	m.auth.UserID = lpResp.UserID.String()
	m.auth.CUserID = lpResp.CUserID.String()
	m.auth.PassToken = lpResp.PassToken.String()
	m.auth.ServiceToken = serviceToken
	m.auth.ExpireTime = time.Now().Add(authExpireDays * 24 * time.Hour).UnixMilli()
	m.saveLocked()
	m.mu.Unlock()
	ClearSpecCache()

	s.set("success", "登录成功")
}

// QRStatus 查询扫码会话状态。
func QRStatus(sessionID string) (status, message string, ok bool) {
	v, exists := qrSessions.Load(sessionID)
	if !exists {
		return "failed", "登录会话不存在或已过期，请重新获取二维码", false
	}
	s, _ := v.(*qrSession)
	if s == nil {
		return "failed", "登录会话异常", false
	}
	status, message = s.snapshot()
	if status == "success" {
		qrSessions.Delete(sessionID)
	}
	return status, message, true
}

// Refresh 使用 passToken 免扫码换取新的 serviceToken。
func (m *Manager) Refresh() error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	a := m.requestAuth()
	if a.PassToken == "" {
		return errors.New("没有可用的免扫码凭证，请重新扫码登录")
	}

	client := newPassportClient(false)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	body, _, err := httpGet(ctx, client, serviceLoginURL, a)
	if err != nil {
		return fmt.Errorf("刷新登录失败: %w", err)
	}
	first, err := parseLoginBody(body)
	if err != nil {
		return err
	}
	if first.Code != 0 {
		return fmt.Errorf("免扫码登录失败 code=%d %s", first.Code, first.Description)
	}
	if first.SSecurity == "" || first.Location == "" {
		return errors.New("免扫码登录未返回 ssecurity/location")
	}

	_, locResp, err := httpGet(ctx, client, first.Location, a)
	if err != nil {
		return fmt.Errorf("获取 serviceToken 失败: %w", err)
	}
	serviceToken := ""
	if locResp != nil {
		for _, ck := range locResp.Cookies() {
			if ck.Name == "serviceToken" {
				serviceToken = ck.Value
			}
		}
	}
	if serviceToken == "" {
		return errors.New("登录回调未下发 serviceToken")
	}

	m.mu.Lock()
	m.auth.SSecurity = first.SSecurity
	m.auth.ServiceToken = serviceToken
	m.auth.ExpireTime = time.Now().Add(authExpireDays * 24 * time.Hour).UnixMilli()
	m.saveLocked()
	m.mu.Unlock()
	ClearSpecCache()
	return nil
}

func buildUA(passO string) string {
	return fmt.Sprintf(
		"Android-15-11.0.701-Xiaomi-23046RP50C-OS2.0-%s-CN-%s-%s-SmartHome-MI_APP_STORE-%s|%s|%s-64",
		randomHex(40), randomHex(32), randomHex(32), randomHex(40), randomHex(40), passO)
}

func randomHex(n int) string {
	const chars = "0123456789abcdef"
	b := make([]byte, n)
	raw := make([]byte, n)
	_, _ = rand.Read(raw)
	for i := range b {
		b[i] = chars[int(raw[i])%len(chars)]
	}
	return string(b)
}

func randomBase64URL(n int) string {
	const chars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_-"
	b := make([]byte, n)
	raw := make([]byte, n)
	_, _ = rand.Read(raw)
	for i := range b {
		b[i] = chars[int(raw[i])%len(chars)]
	}
	return string(b)
}
