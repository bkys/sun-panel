package panel

import (
	"sun-panel/api/api_v1"
	"sun-panel/api/api_v1/middleware"

	"github.com/gin-gonic/gin"
)

func InitMiHomeRouter(router *gin.RouterGroup) {
	api := api_v1.ApiGroupApp.ApiPanel.MiHomeApi

	// 米家账号管理 / 登录（仅管理员）
	admin := router.Group("/panel/mijia/account", middleware.LoginInterceptor, middleware.AdminInterceptor)
	{
		admin.POST("/status", api.AccountStatus)
		admin.POST("/qrStart", api.QRStart)
		admin.POST("/qrStatus", api.QRStatus)
		admin.POST("/logout", api.Logout)
		admin.POST("/refresh", api.Refresh)
	}

	// 设备控制（需登录）
	r := router.Group("/panel/mijia", middleware.LoginInterceptor)
	{
		r.POST("/devices", api.Devices)
		r.POST("/device/spec", api.DeviceSpec)
		r.POST("/device/detail", api.DeviceDetail)
		r.POST("/device/energy", api.DeviceDailyEnergy)
		r.POST("/device/getProps", api.GetProps)
		r.POST("/device/setProp", api.SetProp)
		r.POST("/device/action", api.RunAction)
	}
}
