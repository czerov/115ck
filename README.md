# 115 CK

从 AetherFlow 独立提取的 115 扫码 CK 获取工具。项目只使用 Go 标准库，网页资源已嵌入单个可执行文件，不依赖数据库或其他 AetherFlow 模块。

## 功能

- 获取 115 登录二维码并轮询扫码状态
- 支持源项目中的全部设备端类型
- Linux、macOS、Windows 自动使用 Web 兼容授权
- 输出文本 CK 与浏览器 JSON Cookie
- 保留 3 分钟扫码会话和长轮询超时容错
- 提供直连与环境代理的网络对照检测
- 可选 HTTP Basic Auth

## 本机运行

需要 Go 1.22 或更高版本：

```powershell
go run .
```

打开 <http://127.0.0.1:8080>。

也可以先构建：

```powershell
go test ./...
go build -o 115ck.exe .
.\115ck.exe
```

## Docker

```powershell
docker compose up -d --build
```

Compose 默认只映射到宿主机 `127.0.0.1:8080`。

## 配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | HTTP 监听地址 |
| `BASIC_AUTH_USER` | 空 | Basic Auth 用户名 |
| `BASIC_AUTH_PASSWORD` | 空 | Basic Auth 密码 |
| `HTTP_PROXY` / `HTTPS_PROXY` | 空 | 仅供“检测连接”的代理对照请求使用 |

监听非本机地址时，应同时配置 Basic Auth，并通过 HTTPS 反向代理提供访问：

```powershell
$env:ADDR = ":8080"
$env:BASIC_AUTH_USER = "admin"
$env:BASIC_AUTH_PASSWORD = "change-this-password"
go run .
```

扫码和 CK 绑定请求沿用源项目的硬直连策略，不读取系统或环境代理。CK 只保存在当前进程内存中，会话完成 30 分钟后自动清理，服务不会写入磁盘。

## API

- `GET /api/health`
- `GET /api/115-cookie/apps`
- `POST /api/115-cookie/qrcode`，请求体：`{"app":"alipaymini"}`
- `GET /api/115-cookie/sessions/{id}`
- `POST /api/115-cookie/network-check`，请求体：`{"app":"alipaymini","proxy_mode":"direct"}`
