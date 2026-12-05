package mijia

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const apiBase = "https://api.mijia.tech/app"

// Client 米家云端 API 客户端（api.mijia.tech/app）。
type Client struct {
	auth AuthData
	http *http.Client
}

func NewClient(a AuthData) *Client {
	return &Client{
		auth: a,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

// ---------- 设备 / 家庭模型 ----------

type Home struct {
	ID    FlexString `json:"id"`
	UID   int64      `json:"uid"`
	Name  string     `json:"name"`
	Rooms []Room     `json:"roomlist"`
}

type Room struct {
	ID   FlexString `json:"id"`
	Name string     `json:"name"`
	Dids []string   `json:"dids"`
}

type Device struct {
	Did         string          `json:"did"`
	Name        string          `json:"name"`
	Model       string          `json:"model"`
	SpecType    string          `json:"spec_type"`
	IsOnline    bool            `json:"isOnline"`
	HomeID      FlexString      `json:"home_id"`
	UID         int64           `json:"uid"`
	SubclassID  FlexString      `json:"subclass_id"`
	DevPicInfo  json.RawMessage `json:"devPicInfo"`
	IconRaw     json.RawMessage `json:"icon"`
	IconRealRaw json.RawMessage `json:"icon_real"`
	DeviceIcon  json.RawMessage `json:"deviceIcon"`
	IconURLRaw  json.RawMessage `json:"iconUrl"`

	HomeName string `json:"homeName"`
	RoomName string `json:"roomName"`
	Artwork  string `json:"artwork"`
}

type PropKey struct {
	Did  string `json:"did"`
	Siid int    `json:"siid"`
	Piid int    `json:"piid"`
}

// ---------- 请求封装 ----------

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", c.auth.UA)
	req.Header.Set("accept-encoding", "identity")
	req.Header.Set("miot-accept-encoding", "GZIP")
	req.Header.Set("miot-encrypt-algorithm", "ENCRYPT-RC4")
	req.Header.Set("x-xiaomi-protocal-flag-cli", "PROTOCAL-HTTP2")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", fmt.Sprintf(
		"cUserId=%s; yetAnotherServiceToken=%s; serviceToken=%s; channel=MI_APP_STORE; countryCode=CN; PassportDeviceId=%s; locale=zh_CN",
		c.auth.CUserID, c.auth.ServiceToken, c.auth.ServiceToken, c.auth.DeviceID))
}

func (c *Client) postSigned(uri string, data interface{}) ([]byte, string, error) {
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return nil, "", err
	}
	nonce := GenNonce()
	form := BuildEncParams(uri, http.MethodPost, c.auth.SSecurity, nonce, map[string]string{
		"data": string(dataJSON),
	})

	values := url.Values{}
	for k, v := range form {
		values.Set(k, v)
	}

	req, err := http.NewRequest(http.MethodPost, apiBase+uri, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, nonce, err
	}
	c.setHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nonce, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nonce, err
	}
	return body, nonce, nil
}

func (c *Client) decodeResponse(body []byte, nonce string) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(body)
	if json.Valid(trimmed) {
		return append([]byte(nil), trimmed...), nil
	}

	signedNonce := SignedNonce(c.auth.SSecurity, nonce)
	plain := rc4Decrypt(signedNonce, string(trimmed))
	if json.Valid(bytes.TrimSpace(plain)) {
		return plain, nil
	}

	if zr, err := gzip.NewReader(bytes.NewReader(plain)); err == nil {
		defer zr.Close()
		if unzipped, err := io.ReadAll(zr); err == nil && json.Valid(bytes.TrimSpace(unzipped)) {
			return unzipped, nil
		}
	}

	return nil, fmt.Errorf("无法解析米家接口响应")
}

func (c *Client) request(uri string, data interface{}) (json.RawMessage, error) {
	body, nonce, err := c.postSigned(uri, data)
	if err != nil {
		return nil, err
	}
	decoded, err := c.decodeResponse(body, nonce)
	if err != nil {
		return nil, err
	}

	var env struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(decoded, &env); err != nil {
		return nil, err
	}
	if env.Code != 0 {
		msg := env.Message
		if msg == "" {
			msg = "未知错误"
		}
		return nil, fmt.Errorf("米家 API 错误 %d: %s", env.Code, msg)
	}
	if len(env.Result) == 0 || string(env.Result) == "null" {
		return decoded, nil
	}
	return env.Result, nil
}

// ---------- 家庭与设备 ----------

func (c *Client) GetHomes() ([]Home, error) {
	raw, err := c.request("/v2/homeroom/gethome_merged", map[string]interface{}{
		"fg": true, "fetch_share": true, "fetch_share_dev": true,
		"fetch_cariot": true, "limit": 300, "app_ver": 7, "plat_form": 0,
	})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Homelist []Home `json:"homelist"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return resp.Homelist, nil
}

func (c *Client) GetDevices() ([]Device, error) {
	homes, err := c.GetHomes()
	if err != nil {
		return nil, err
	}

	all := make([]Device, 0)
	seen := make(map[string]bool)
	var lastErr error

	for _, home := range homes {
		devices, err := c.getHomeDevices(home)
		if err != nil {
			lastErr = err
			continue
		}
		for _, d := range devices {
			if d.Did == "" || seen[d.Did] {
				continue
			}
			seen[d.Did] = true
			all = append(all, d)
		}
	}

	if len(all) == 0 && lastErr != nil {
		return nil, lastErr
	}

	// 共享设备 / 个人蓝牙设备
	if shared, err := c.getSharedDevices(); err == nil {
		for _, d := range shared {
			if d.Did == "" || seen[d.Did] {
				continue
			}
			seen[d.Did] = true
			all = append(all, d)
		}
	}

	// 设备列表经常不下发图标，按米家 App 的顺序补齐：
	// 设备自带封面 -> 内置替换图标目录 -> 产品拟物图库。
	c.fillArtwork(all)

	return all, nil
}

func (c *Client) getHomeDevices(home Home) ([]Device, error) {
	homeID, err := strconv.ParseInt(home.ID.String(), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("家庭 id 不合法: %s", home.ID.String())
	}

	raw, err := c.request("/home/home_device_list", map[string]interface{}{
		"home_owner": home.UID, "home_id": homeID, "limit": 200, "start_did": "",
		"get_split_device": true, "support_smart_home": true,
		"get_cariot_device": true, "get_third_device": true,
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		DeviceInfo []Device `json:"device_info"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	rooms := make(map[string]string)
	for _, room := range home.Rooms {
		name := room.Name
		if name == "" {
			name = "未命名房间"
		}
		for _, did := range room.Dids {
			rooms[did] = name
		}
	}

	for i := range resp.DeviceInfo {
		d := &resp.DeviceInfo[i]
		d.HomeID = home.ID
		d.HomeName = home.Name
		d.Artwork = extractArtwork(d)
		assignRoom(d, rooms)
	}

	return resp.DeviceInfo, nil
}

func (c *Client) getSharedDevices() ([]Device, error) {
	raw, err := c.request("/v2/home/device_list_page", map[string]interface{}{
		"ssid": "<unknown ssid>", "bssid": "02:00:00:00:00:00",
		"getVirtualModel": true, "getHuamiDevices": 1, "get_split_device": true,
		"support_smart_home": true, "get_cariot_device": true, "get_third_device": true,
		"get_phone_device": true, "get_miwear_device": true,
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		List []Device `json:"list"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	out := make([]Device, 0, len(resp.List))
	for i := range resp.List {
		d := &resp.List[i]
		if d.Did == "" {
			continue
		}
		hasSpec := strings.HasPrefix(strings.ToLower(d.SpecType), "urn:miot-spec")
		isBle := strings.HasPrefix(strings.ToLower(d.Did), "blt.")
		if !hasSpec && !isBle {
			continue
		}
		model := strings.ToLower(d.Model)
		if strings.Contains(model, "phone") || strings.Contains(model, "watch") ||
			strings.Contains(model, "wear") || strings.Contains(model, "band") ||
			strings.Contains(model, "pad") || strings.Contains(model, "tablet") {
			continue
		}
		d.HomeName = "共享/个人设备"
		d.RoomName = "共享设备"
		d.Artwork = extractArtwork(d)
		out = append(out, *d)
	}
	return out, nil
}

func assignRoom(d *Device, rooms map[string]string) {
	if room, ok := rooms[d.Did]; ok {
		d.RoomName = room
		return
	}
	// group.xxx / blt.3.x 不能按第一个点截断
	if strings.HasPrefix(d.Did, "group.") || strings.HasPrefix(d.Did, "blt.") {
		d.RoomName = "未分配房间"
		return
	}
	if i := strings.Index(d.Did, ".s"); i > 0 {
		if room, ok := rooms[d.Did[:i]]; ok {
			d.RoomName = room
			return
		}
	}
	d.RoomName = "未分配房间"
}

func extractArtwork(d *Device) string {
	if len(d.DevPicInfo) > 0 {
		if u := artworkFromDevPic(d.DevPicInfo); u != "" {
			return u
		}
	}
	for _, raw := range []json.RawMessage{d.IconRaw, d.IconRealRaw, d.DeviceIcon, d.IconURLRaw} {
		if u := rawString(raw); u != "" {
			if n := normalizeArtworkURL(u); n != "" {
				return n
			}
		}
	}
	return ""
}

func artworkFromDevPic(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	if trimmed[0] == '{' {
		var obj map[string]interface{}
		if json.Unmarshal(trimmed, &obj) == nil {
			for _, key := range []string{"logo", "icon", "image"} {
				if v, ok := obj[key].(string); ok {
					if n := normalizeArtworkURL(v); n != "" {
						return n
					}
				}
			}
		}
		return ""
	}
	if trimmed[0] == '"' {
		var text string
		if json.Unmarshal(trimmed, &text) != nil || strings.TrimSpace(text) == "" {
			return ""
		}
		if strings.HasPrefix(strings.TrimSpace(text), "{") {
			var obj map[string]interface{}
			if json.Unmarshal([]byte(text), &obj) == nil {
				if v, ok := obj["logo"].(string); ok {
					if n := normalizeArtworkURL(v); n != "" {
						return n
					}
				}
			}
		}
		return normalizeArtworkURL(text)
	}
	return ""
}

func rawString(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || trimmed[0] != '"' {
		return ""
	}
	var s string
	if json.Unmarshal(trimmed, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func normalizeArtworkURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "//") {
		u = "https:" + u
	} else if strings.HasPrefix(u, "/") {
		u = "https://cdn.fds.api.xiaomi.com" + u
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	if !strings.Contains(u, "/") || !strings.Contains(u, ".") {
		return ""
	}
	return "https://cdn.fds.api.xiaomi.com/" + strings.TrimLeft(u, "/")
}

var (
	subclassIconsMu  sync.Mutex
	subclassIcons    map[uint32]string
	subclassIconsAt  time.Time
	productIconCache sync.Map // 小写型号 -> icon_real
)

// fillArtwork 按米家 App 的优先级补齐设备拟物图：
// 设备自带封面 -> 内置替换图标目录 -> 产品拟物图库。
func (c *Client) fillArtwork(devices []Device) {
	if len(devices) == 0 {
		return
	}

	needSubclass := false
	for i := range devices {
		if devices[i].Artwork == "" && parseSubclassID(devices[i].SubclassID.String()) > 0 {
			needSubclass = true
			break
		}
	}
	if needSubclass {
		icons := c.getSubclassIcons()
		for i := range devices {
			if devices[i].Artwork != "" {
				continue
			}
			id := parseSubclassID(devices[i].SubclassID.String())
			if id > 0 {
				if u, ok := icons[id]; ok {
					devices[i].Artwork = u
				}
			}
		}
	}

	models := make([]string, 0)
	seenModel := make(map[string]bool)
	for i := range devices {
		if devices[i].Artwork != "" || strings.TrimSpace(devices[i].Model) == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(devices[i].Model))
		if seenModel[key] {
			continue
		}
		seenModel[key] = true
		models = append(models, strings.TrimSpace(devices[i].Model))
	}
	if len(models) == 0 {
		return
	}

	urls := c.getProductIcons(models)
	for i := range devices {
		if devices[i].Artwork != "" {
			continue
		}
		if u, ok := urls[strings.ToLower(strings.TrimSpace(devices[i].Model))]; ok {
			devices[i].Artwork = u
		}
	}
}

func parseSubclassID(raw string) uint32 {
	v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 32)
	if err != nil {
		return 0
	}
	return uint32(v)
}

// getSubclassIcons 米家 App 内置的替换图标目录（id → 图片），10 分钟缓存。
func (c *Client) getSubclassIcons() map[uint32]string {
	subclassIconsMu.Lock()
	defer subclassIconsMu.Unlock()

	if subclassIcons != nil && time.Since(subclassIconsAt) < 10*time.Minute {
		return subclassIcons
	}

	out := make(map[uint32]string)
	raw, err := c.request("/v2/device/switch_subclass", map[string]interface{}{})
	if err == nil {
		var rows []struct {
			ID   uint32 `json:"id"`
			Icon string `json:"proxy_category_icon"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			for _, row := range rows {
				if row.ID == 0 || strings.TrimSpace(row.Icon) == "" {
					continue
				}
				if u := normalizeArtworkURL(row.Icon); u != "" {
					out[row.ID] = u
				}
			}
		}
	}

	subclassIcons = out
	subclassIconsAt = time.Now()
	return out
}

// GetProductIcon 按型号获取产品拟物图，供详情接口补齐设备图标。
func (c *Client) GetProductIcon(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	key := strings.ToLower(model)
	if v, ok := productIconCache.Load(key); ok {
		return v.(string)
	}
	urls := c.getProductIcons([]string{model})
	if u, ok := urls[key]; ok {
		return u
	}
	return ""
}

// getProductIcons 产品拟物图：型号 → icon_real，整批请求，失败不影响设备列表。
func (c *Client) getProductIcons(models []string) map[string]string {
	out := make(map[string]string)
	if len(models) == 0 {
		return out
	}

	for start := 0; start < len(models); start += 100 {
		end := start + 100
		if end > len(models) {
			end = len(models)
		}
		batch := models[start:end]

		raw, err := c.request("/v2/productconfig/single_pull", map[string]interface{}{
			"models": batch,
			"keys":   []string{"model", "name", "icon_real"},
		})
		if err != nil {
			continue
		}

		var rows []struct {
			Model    string `json:"model"`
			IconReal string `json:"icon_real"`
		}
		if json.Unmarshal(raw, &rows) != nil {
			continue
		}
		for _, row := range rows {
			model := strings.TrimSpace(row.Model)
			if model == "" || strings.TrimSpace(row.IconReal) == "" {
				continue
			}
			if u := normalizeArtworkURL(row.IconReal); u != "" {
				key := strings.ToLower(model)
				out[key] = u
				productIconCache.Store(key, u)
			}
		}
	}
	return out
}

// ---------- 规格 ----------

var specCache sync.Map

func ClearSpecCache() {
	specCache.Range(func(k, _ interface{}) bool {
		specCache.Delete(k)
		return true
	})
}

// GetSpecFor 获取设备规格：同 spec_type 共用缓存；设备级接口失败时回退公开规格站。
func (c *Client) GetSpecFor(did, specType string) (*DeviceSpec, error) {
	key := specType
	if key == "" {
		key = did
	}
	if v, ok := specCache.Load(key); ok {
		if spec, _ := v.(*DeviceSpec); spec != nil {
			return spec, nil
		}
	}

	spec, err := c.GetSpec(did)
	if err == nil && spec != nil && spec.Valid {
		specCache.Store(key, spec)
		return spec, nil
	}
	firstErr := err

	if specType != "" {
		for _, candidate := range publicSpecCandidates(specType) {
			if public, perr := c.GetSpecByType(candidate); perr == nil && public != nil && public.Valid {
				specCache.Store(key, public)
				return public, nil
			}
		}
	}

	if firstErr == nil {
		firstErr = fmt.Errorf("设备规格为空")
	}
	return nil, firstErr
}

func (c *Client) GetSpec(did string) (*DeviceSpec, error) {
	raw, err := c.request("/miotspec/device/getspec", map[string]interface{}{
		"did": did, "force": false, "language": "zh_CN",
	})
	if err != nil {
		return nil, err
	}
	return ParseSpec(raw), nil
}

func (c *Client) GetSpecByType(specType string) (*DeviceSpec, error) {
	target := "https://miot-spec.org/miot-spec-v2/instance?type=" + url.QueryEscape(specType)
	resp, err := c.http.Get(target)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("公开规格站返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return ParseSpec(body), nil
}

func publicSpecCandidates(specType string) []string {
	candidates := []string{specType}
	parts := strings.Split(specType, ":")
	// urn:miot-spec-v2:device:0000A001:model:1 -> 去掉 0000XXXX 段
	if len(parts) >= 6 && strings.HasPrefix(parts[3], "0000") {
		trimmed := make([]string, 0, len(parts)-1)
		trimmed = append(trimmed, parts[:3]...)
		trimmed = append(trimmed, parts[4:]...)
		candidates = append(candidates, strings.Join(trimmed, ":"))
	}
	return candidates
}

// ---------- 属性读写 / 动作 ----------

func (c *Client) GetProps(keys []PropKey) (map[string]interface{}, error) {
	out := make(map[string]interface{})
	if len(keys) == 0 {
		return out, nil
	}

	for start := 0; start < len(keys); start += 40 {
		end := start + 40
		if end > len(keys) {
			end = len(keys)
		}
		chunk := keys[start:end]

		params := make([]map[string]interface{}, 0, len(chunk))
		for _, k := range chunk {
			params = append(params, map[string]interface{}{
				"did": k.Did, "siid": k.Siid, "piid": k.Piid,
			})
		}

		raw, err := c.request("/miotspec/prop/get", map[string]interface{}{
			"params": params, "datasource": 1,
		})
		if err != nil {
			return out, err
		}

		var items []struct {
			Did   string          `json:"did"`
			Siid  int             `json:"siid"`
			Piid  int             `json:"piid"`
			Code  int             `json:"code"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			return out, err
		}

		for _, item := range items {
			key := fmt.Sprintf("%s:%d:%d", item.Did, item.Siid, item.Piid)
			if item.Code < 0 {
				out[key] = nil
				continue
			}
			if len(item.Value) == 0 {
				out[key] = nil
				continue
			}
			out[key] = decodeValue(item.Value)
		}
	}
	return out, nil
}

func decodeValue(raw json.RawMessage) interface{} {
	var v interface{}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	if f, ok := v.(float64); ok {
		if f == math.Trunc(f) && math.Abs(f) < 1e15 {
			return int64(f)
		}
	}
	return v
}

type resultCodeItem struct {
	Code    *int   `json:"code"`
	Message string `json:"message"`
}

func checkResultCode(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		var items []resultCodeItem
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil
		}
		for _, item := range items {
			if item.Code != nil && *item.Code < 0 {
				return fmt.Errorf("设备拒绝执行（code %d %s）", *item.Code, item.Message)
			}
		}
		return nil
	}
	if trimmed[0] == '{' {
		var item resultCodeItem
		if err := json.Unmarshal(trimmed, &item); err != nil {
			return nil
		}
		if item.Code != nil && *item.Code < 0 {
			return fmt.Errorf("设备拒绝执行（code %d %s）", *item.Code, item.Message)
		}
	}
	return nil
}

func (c *Client) SetProp(key PropKey, value interface{}) error {
	raw, err := c.request("/miotspec/prop/set", map[string]interface{}{
		"params": []map[string]interface{}{{
			"did": key.Did, "siid": key.Siid, "piid": key.Piid, "value": value,
		}},
	})
	if err != nil {
		return err
	}
	return checkResultCode(raw)
}

func (c *Client) RunAction(did string, siid, aiid int, input interface{}) error {
	params := map[string]interface{}{
		"did": did, "siid": siid, "aiid": aiid,
	}
	if input != nil {
		params["in"] = input
	}
	raw, err := c.request("/miotspec/action", map[string]interface{}{"params": params})
	if err != nil {
		return err
	}
	return checkResultCode(raw)
}

// EnergyStat 设备今天的云端用电统计。
type EnergyStat struct {
	Kwh     float64 `json:"kwh"`
	HasData bool    `json:"hasData"`
	Key     string  `json:"key,omitempty"`
}

type statItem struct {
	Time  int64           `json:"time"`
	Value json.RawMessage `json:"value"`
}

// GetDailyEnergy 取设备今天的云端用电量（度）。
// 走米家 app/v2/user/statistics 的日统计，与米家 App 的「电量统计」同源；
// key 因型号而异，依次尝试 power-consumption / electric-power 的 siid.piid 与 powerCost。
func (c *Client) GetDailyEnergy(did, specType string) (*EnergyStat, error) {
	if did == "" {
		return nil, fmt.Errorf("缺少设备 DID")
	}
	spec, _ := c.GetSpecFor(did, specType)

	keys := make([]string, 0, 6)
	seen := map[string]bool{}
	addKey := func(key string) {
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		keys = append(keys, key)
	}
	scale := 1.0
	if spec != nil {
		for _, name := range []string{"power-consumption", "electric-power"} {
			for _, p := range spec.Properties {
				if p.Name != name {
					continue
				}
				key := fmt.Sprintf("%d.%d", p.Siid, p.Piid)
				addKey(key)
				addKey("prop." + key)
				if name == "power-consumption" {
					if s := counterScale(p); s > 0 {
						scale = s
					}
				}
				break
			}
		}
	}
	addKey("powerCost")

	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var lastErr error
	for _, key := range keys {
		raw, err := c.request("/v2/user/statistics", map[string]interface{}{
			"did":        did,
			"key":        key,
			"data_type":  "stat_day_v3",
			"time_start": start.Unix(),
			"time_end":   now.Unix(),
			"limit":      0,
		})
		if err != nil {
			lastErr = err
			continue
		}
		value, ok := latestStatValue(raw)
		if !ok {
			continue
		}
		kwh := value
		if scale > 0 && scale != 1 {
			kwh = value * scale
		} else if value > 10000 {
			kwh = value / 100
		}
		return &EnergyStat{Kwh: kwh, HasData: true, Key: key}, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return &EnergyStat{HasData: false}, nil
}

func latestStatValue(raw json.RawMessage) (float64, bool) {
	var items []statItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, false
	}
	for i := len(items) - 1; i >= 0; i-- {
		if v, ok := parseStatValue(items[i].Value); ok {
			return v, true
		}
	}
	return 0, false
}

// parseStatValue 统计值形如 "[22638]" / "22638" / "[51.8,56.9]"（多值取第一个）。
func parseStatValue(raw json.RawMessage) (float64, bool) {
	text := strings.TrimSpace(string(raw))
	text = strings.Trim(text, "\"")
	text = strings.TrimPrefix(text, "[")
	if idx := strings.Index(text, ","); idx >= 0 {
		text = text[:idx]
	}
	text = strings.Trim(text, "\"] ")
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// counterScale 累计耗电量属性上报值的倍率（规格描述里常见 0,01Kwh / 0,001Kwh）。
func counterScale(p SpecProperty) float64 {
	desc := strings.ToLower(p.Desc)
	switch {
	case strings.Contains(desc, "0,01") || strings.Contains(desc, "0.01"):
		return 0.01
	case strings.Contains(desc, "0,001") || strings.Contains(desc, "0.001"):
		return 0.001
	}
	if strings.ToLower(strings.TrimSpace(p.Unit)) == "wh" {
		return 0.001
	}
	return 1
}
