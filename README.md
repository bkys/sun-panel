
[[ 简体中文 ]](https://doc.sun-panel.top/zh_cn/) |
[[ English ]](https://doc.sun-panel.top/)

<div align=center>

<img src="./doc/images/logo.png" width="100" height="100" />

# Sun-Panel

[![Github](https://img.shields.io/badge/Github-123456?logo=github&labelColor=242424)](https://github.com/hslr-s/sun-panel)
[![Gitee](https://img.shields.io/badge/Gitee-123456?logo=gitee&labelColor=c71d23)](https://gitee.com/hslr/sun-panel)
[![docker](https://img.shields.io/badge/docker-123456?logo=docker&logoColor=fff&labelColor=1c7aed)](https://hub.docker.com/r/hslr/sun-panel) 
[![Bilibili](https://img.shields.io/badge/Bilibili-123456?logo=bilibili&logoColor=fff&labelColor=fb7299)](https://space.bilibili.com/27407696/channel/collectiondetail?sid=2023810)
[![YouTube](https://img.shields.io/badge/YouTube-123456?logo=youtube&labelColor=ff0000)](https://www.youtube.com/channel/UCKwbFmKU25R602z6P2fgPYg)
<br>
[![GitHub Release](https://img.shields.io/github/v/release/hslr-s/sun-panel?include_prereleases&color=4fb3bb)](https://github.com/hslr-s/sun-panel/releases)
[![GitHub User's stars](https://img.shields.io/github/stars/hslr-s%2Fsun-panel?style=flat&logo=github)](https://github.com/hslr-s/sun-panel)
[![github downloads](https://img.shields.io/github/downloads/hslr-s/sun-panel/total.svg?logo=github)](https://github.com/hslr-s/sun-panel/releases)
[![docker pulls](https://img.shields.io/docker/pulls/hslr/sun-panel.svg?logo=docker)](https://hub.docker.com/r/hslr/sun-panel)

[[ 中文文档 ]](https://doc.sun-panel.top/zh_cn/) |
[[ Document ]](https://doc.sun-panel.top/) |
[[ Demo ]](http://demo.sun-panel.top) 

A server, NAS navigation panel, Homepage, Browser homepage.
<br>
一个服务器、NAS导航面板、Homepage、浏览器首页。

</div>


![](./doc/images/main-dark.png)

> [!IMPORTANT]
> In order to maintain the livelihood, the author added some [`PRO`](https://pro.sun-panel.top) function, so the project temporarily entered a closed source state.; At present, the latest version of the open source is `v1.3.0`, [Please see the latest version of closed source](https://github.com/hslr-s/sun-panel/releases).; When the modular technology is developed, the separation of the PRO and the programs will be opened again, and the closed source will have no effect on ordinary users.; Let's look forward to open source again, and at the same time, we are welcome to supervise and review the security of the program.


## 😎😃🛡️ Features

- 🍉 Clean interface, powerful functionality, low resource consumption
- 🍊 Easy to use, visual operation, zero-code usage
- 🍠 One-click switch between internal and external network modes
- 🍵 Supports Docker deployment (compatible with Arm systems)
- 🎪 Supports multi-account isolation
- 🎏 Supports viewing system status
- 🫙 Supports custom JS, CSS
- 🍻 Simple usage without the need to connect to an external database
- 🍾 Rich icon styles for free combination, supports [Iconify icon library](https://icon-sets.iconify.design/)
- 🚁 Supports opening small windows in the webpage (some third-party websites may block this feature)
- 🪟 Supports opening items in an independent popup window, sized relative to the main window, for apps that refuse to be embedded (e.g. fnOS apps)
- 🏠 支持米家（Mi Home）云端设备接入：扫码登录、真实设备图标、温湿度/功率/日用电量展示与多键状态显示

## 🖼️ Preview Screenshots

**Various styles, freely combined**

![](./doc/images/icon-small-new.png)
![](./doc/images/transparent-info.png)
![](./doc/images/transparent-small.png)
![](./doc/images/solid-color-info.png)
![](./doc/images/full-color-small.jpg)

**Built-in small windows**

![](./doc/images/window-ssh.png)
![](./doc/images/window-xunlei.png)



## 🐳 Deployment tutorial
[Deployment Tutorial](https://doc.sun-panel.top/usage/quick_deploy.html)

## 🏠 米家（Mi Home）设备接入

在「系统应用 → 米家」中使用米家 App 扫码登录后，即可在首页添加并控制米家设备。

- 支持米家账号扫码登录、凭证自动续期与退出登录（凭证仅保存在本机 `service/target/conf/mijia_auth.json`）
- 首页新增「米家设备」卡片：自动获取设备真实产品图标、房间与在线状态，旧卡片会使用通用图标自动替换为真实图标
- 按设备类型展示关键读数：温湿度计显示温度/湿度；插座显示功率与今日用电量；空调显示温度/湿度；PM2.5、CO2 传感器显示对应数值
- 卡片上的开关改为只读状态显示（防止误触）：单开关显示“开/关”状态胶囊，多键开关以编号状态灯展示每一路，未回读到状态时显示为未知
- 设备控制统一在详情弹窗内进行；多键开关按路展示，状态采用乐观更新与快速回读
- 详情弹窗按 MIoT 服务分组，自动生成开关、档位、滑块等控件，并支持设备动作
- 日用电量来自米家云端「电量统计」，与米家 App 同源；温度/湿度只读取环境服务，避免把插座机身温度当成室温

> 米家接口为非公开接口，官方调整时可能导致登录或控制失效。请妥善保管账号凭证，不要将 `service/target/conf/mijia_auth.json` 提交到公开仓库。

## 🪟 独立小窗打开方式

在「修改项目 → 打开方式」中选择「独立小窗打开」，点击卡片时会按主窗口尺寸弹出独立的浏览器小窗，适合飞牛 fnOS 等禁止 iframe 嵌入的应用。

- 窗口大小按主窗口比例自动计算并居中，避免占满屏幕
- 目标站点会覆盖窗口标题；原生窗口的标题栏与圆角由浏览器/操作系统控制
- 首次点击如被浏览器拦截，请在地址栏允许 Sun-Panel 打开弹窗

## 🍵 Donate

> Open-source development is not easy. If you feel that my project has helped you, you are welcome to [donate](./doc/donate.md) or buy me a cup of tea☕ (please leave your nickname or name in the note if possible). Your support is my motivation, thank you.


<a href="https://www.paypal.me/hslrs">
<img height="60" src="./doc/images/donate/paypal.png" target="_blank"></img> 
</a>


|   |   |
| ------------ | ------------ |
| <img height="300" src="./doc/images/donate/weixin.png"/> |  <img height="300" src="./doc/images/donate/alipay.png" /> |

## 🏖️ Communication group & community

Author：**[红烧猎人](https://blog.enianteam.com/u/sun/content/11)**

[Github Discussions](https://github.com/hslr-s/sun-panel/discussions)

QQ交流群，进不去可以点上方连接联系作者

<img src="./doc/images/qq_group_qr2.png"  height="350" />

## ❤️ Thanks

- [Roc](https://github.com/RocCheng)
- [jackloves111](https://github.com/jackloves111)
- [Rock.L](https://github.com/gitlyp)


---

[![Star History Chart](https://api.star-history.com/svg?repos=hslr-s/sun-panel&type=Date)](https://star-history.com/#hslr-s/sun-panel&Date)
