package panel

import (
	"sort"
	"strings"

	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/lib/mijia"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type MiHomeApi struct {
}

type miHomeQRStatusReq struct {
	SessionID string `json:"sessionId"`
}

type miHomeDeviceReq struct {
	Did      string `json:"did"`
	SpecType string `json:"specType"`
	Model    string `json:"model"`
}

type miHomePropReq struct {
	Did   string      `json:"did"`
	Siid  int         `json:"siid"`
	Piid  int         `json:"piid"`
	Value interface{} `json:"value"`
}

type miHomePropsReq struct {
	Items []mijia.PropKey `json:"items"`
}

type miHomeActionReq struct {
	Did  string      `json:"did"`
	Siid int         `json:"siid"`
	Aiid int         `json:"aiid"`
	In   interface{} `json:"in"`
}

type miHomeDeviceItem struct {
	Did      string `json:"did"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	SpecType string `json:"specType"`
	IsOnline bool   `json:"isOnline"`
	HomeID   string `json:"homeId"`
	HomeName string `json:"homeName"`
	RoomName string `json:"roomName"`
	Icon     string `json:"icon"`
}

func (a *MiHomeApi) AccountStatus(c *gin.Context) {
	apiReturn.SuccessData(c, mijia.DefaultManager().Status())
}

func (a *MiHomeApi) QRStart(c *gin.Context) {
	sessionID, qrImage, err := mijia.DefaultManager().StartQR()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, gin.H{
		"sessionId": sessionID,
		"qrImage":   qrImage,
		"expiresIn": 120,
	})
}

func (a *MiHomeApi) QRStatus(c *gin.Context) {
	req := miHomeQRStatusReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	status, message, _ := mijia.QRStatus(req.SessionID)
	apiReturn.SuccessData(c, gin.H{
		"status":   status,
		"message":  message,
		"loggedIn": mijia.DefaultManager().Status().LoggedIn,
	})
}

func (a *MiHomeApi) Logout(c *gin.Context) {
	mijia.DefaultManager().Logout()
	apiReturn.SuccessData(c, mijia.DefaultManager().Status())
}

func (a *MiHomeApi) Refresh(c *gin.Context) {
	if err := mijia.DefaultManager().Refresh(); err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, mijia.DefaultManager().Status())
}

func (a *MiHomeApi) Devices(c *gin.Context) {
	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	devices, err := client.GetDevices()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	list := make([]miHomeDeviceItem, 0, len(devices))
	for _, d := range devices {
		list = append(list, miHomeDeviceItem{
			Did:      d.Did,
			Name:     d.Name,
			Model:    d.Model,
			SpecType: d.SpecType,
			IsOnline: d.IsOnline,
			HomeID:   d.HomeID.String(),
			HomeName: d.HomeName,
			RoomName: d.RoomName,
			Icon:     d.Artwork,
		})
	}

	sort.SliceStable(list, func(i, j int) bool {
		if list[i].HomeName != list[j].HomeName {
			return list[i].HomeName < list[j].HomeName
		}
		if list[i].RoomName != list[j].RoomName {
			return list[i].RoomName < list[j].RoomName
		}
		return list[i].Name < list[j].Name
	})

	apiReturn.SuccessListData(c, list, int64(len(list)))
}

func (a *MiHomeApi) DeviceSpec(c *gin.Context) {
	req := miHomeDeviceReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Did == "" {
		apiReturn.Error(c, "缺少设备 DID")
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	spec, err := client.GetSpecFor(req.Did, req.SpecType)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, spec)
}

func (a *MiHomeApi) DeviceDetail(c *gin.Context) {
	req := miHomeDeviceReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Did == "" {
		apiReturn.Error(c, "缺少设备 DID")
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	warning := ""
	spec, specErr := client.GetSpecFor(req.Did, req.SpecType)
	if specErr != nil || spec == nil || !spec.Valid {
		warning = "未能获取设备规格，已使用通用开关属性"
		spec = &mijia.DeviceSpec{
			Services: []string{},
			Properties: []mijia.SpecProperty{{
				Siid: 2, Piid: 1, Name: "on", Desc: "开关", Format: "bool",
				Readable: true, Writable: true, Step: 1, Kind: "toggle",
			}},
			Actions: []mijia.SpecAction{},
			Valid:   true,
		}
	}

	keys := make([]mijia.PropKey, 0, len(spec.Properties))
	for _, p := range spec.Properties {
		if !p.Readable && !p.Writable {
			continue
		}
		keys = append(keys, mijia.PropKey{Did: req.Did, Siid: p.Siid, Piid: p.Piid})
		if len(keys) >= 80 {
			break
		}
	}

	values := map[string]interface{}{}
	if len(keys) > 0 {
		if v, err := client.GetProps(keys); err == nil || len(v) > 0 {
			values = v
		}
	}

	// 详情页只针对单台设备，去掉 did 前缀，前端按 siid:piid 取值。
	detailValues := make(map[string]interface{}, len(values))
	prefix := req.Did + ":"
	for k, v := range values {
		detailValues[strings.TrimPrefix(k, prefix)] = v
	}

	icon := ""
	if req.Model != "" {
		icon = client.GetProductIcon(req.Model)
	}

	apiReturn.SuccessData(c, gin.H{
		"spec":    spec,
		"values":  detailValues,
		"warning": warning,
		"icon":    icon,
	})
}

// DeviceDailyEnergy 取设备今天的云端用电量（度）。
func (a *MiHomeApi) DeviceDailyEnergy(c *gin.Context) {
	req := miHomeDeviceReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Did == "" {
		apiReturn.Error(c, "缺少设备 DID")
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	stat, err := client.GetDailyEnergy(req.Did, req.SpecType)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, gin.H{
		"kwh":     stat.Kwh,
		"hasData": stat.HasData,
	})
}

func (a *MiHomeApi) GetProps(c *gin.Context) {
	req := miHomePropsReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if len(req.Items) == 0 {
		apiReturn.SuccessData(c, gin.H{"values": map[string]interface{}{}})
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	values, err := client.GetProps(req.Items)
	if err != nil && len(values) == 0 {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, gin.H{"values": values})
}

func (a *MiHomeApi) SetProp(c *gin.Context) {
	req := miHomePropReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Did == "" || req.Siid <= 0 || req.Piid <= 0 {
		apiReturn.Error(c, "设备属性参数不完整")
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}

	key := mijia.PropKey{Did: req.Did, Siid: req.Siid, Piid: req.Piid}
	if err := client.SetProp(key, req.Value); err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.Success(c)
}

func (a *MiHomeApi) RunAction(c *gin.Context) {
	req := miHomeActionReq{}
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Did == "" || req.Siid <= 0 || req.Aiid <= 0 {
		apiReturn.Error(c, "动作参数不完整")
		return
	}

	client, err := mijia.DefaultManager().Client()
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	if err := client.RunAction(req.Did, req.Siid, req.Aiid, req.In); err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.Success(c)
}
