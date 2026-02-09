# SSR 代理服务

基于 Go + Gin 的 SSR/SS 代理管理服务：接收 SSR 协议参数，通过 Docker 启动 `ss-local` 容器，对外提供 SOCKS5 代理地址，并支持测试、检查、关闭实例。

---

## 一、环境依赖

| 依赖     | 说明 |
|----------|------|
| Go 1.21+ | 编译本服务 |
| Docker   | 运行 `ghcr.io/jorben/ssr-local:latest`，用于启动 ss-local 容器 |

服务器需能执行 `docker run` 且可拉取上述镜像。

---

## 二、部署

### 2.1 编译（在开发机）

**Linux 可执行文件（推荐在服务器上运行）：**

```bash
cd <项目目录>
set GOOS=linux
set GOARCH=amd64
go build -o ssr .
```

Windows PowerShell 下可写为：

```powershell
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o ssr .
```

生成的 `ssr` 为无后缀可执行文件，上传到 Linux 服务器使用。

### 2.2 上传与运行（在服务器）

```bash
# 上传 ssr 到服务器，例如 /data
cd /data
chmod +x ssr

# 前台运行（调试）
./ssr

# 后台运行
nohup ./ssr > ssr.log 2>&1 &
```

服务默认监听 **0.0.0.0:8080**。

### 2.3 防火墙与安全组

- **8080**：本服务 HTTP API（/test、/request、/check、/close、/health），若需外网访问，需在云安全组和本机防火墙放行。
- **1080、1081、…**：SOCKS5 代理端口（由 `docker run -p` 动态映射），若外部直连 SOCKS5，需放行对应端口。

**firewalld 示例：**

```bash
sudo firewall-cmd --permanent --add-port=8080/tcp
sudo firewall-cmd --reload
```

---

## 三、接口说明

**Base URL**：`http://<服务IP>:8080`（本机可为 `http://127.0.0.1:8080`）

---

### 3.1 健康检查

| 项目 | 说明 |
|------|------|
| 方法 | `GET` |
| 路径 | `/health` |
| 请求体 | 无 |
| 响应 | `{"status":"ok","ts":<Unix 时间戳}>` |

---

### 3.2 测试代理（创建实例并返回 SOCKS5 地址）

| 项目 | 说明 |
|------|------|
| 方法 | `POST` |
| 路径 | `/test` |
| Content-Type | `application/json` |

**请求体参数：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| config | object | 是 | SSR/SS 节点配置 |
| config.server_ip | string | 是 | 服务器 IP 或域名 |
| config.server_port | int | 是 | 服务器端口 |
| config.password | string | 是 | 密码 |
| config.method | string | 是 | 加密方式，如 `aes-256-cfb`、`chacha20` |
| config.protocol | string | 否 | 协议，默认 `origin` |
| config.obfs | string | 否 | 混淆，默认 `plain` |

**响应参数：**

| 字段 | 类型 | 说明 |
|------|------|------|
| success | bool | 是否成功 |
| error | string | 失败时错误信息 |
| exit_ip | string | 成功时出口 IP |
| latency_ms | int64 | 成功时延迟（毫秒） |
| proxy_addr | string | 成功时 SOCKS5 地址，如 `127.0.0.1:1081` |
| instance_id | string | 成功时实例 ID，用于 `/check`、`/close` |

---

### 3.3 通过代理发起 HTTP 请求

| 项目 | 说明 |
|------|------|
| 方法 | `POST` |
| 路径 | `/request` |
| Content-Type | `application/json` |

**请求体参数：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| config | object | 是 | 同 `/test` 的 config，用于临时起一个代理实例 |
| config.server_ip | string | 是 | 同 `/test` |
| config.server_port | int | 是 | 同 `/test` |
| config.password | string | 是 | 同 `/test` |
| config.method | string | 是 | 同 `/test` |
| config.protocol | string | 否 | 默认 `origin` |
| config.obfs | string | 否 | 默认 `plain` |
| url | string | 是 | 要请求的 URL |
| method | string | 否 | HTTP 方法，默认 `GET` |
| headers | object | 否 | 请求头，key-value |
| body | string | 否 | 请求体 |

**响应参数：**

| 字段 | 类型 | 说明 |
|------|------|------|
| status_code | int | HTTP 状态码 |
| headers | object | 响应头 |
| body | string | 响应体 |

---

### 3.4 检查实例是否可用

| 项目 | 说明 |
|------|------|
| 方法 | `POST` |
| 路径 | `/check` |
| Content-Type | `application/json` |

**请求体参数：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | `/test` 返回的实例 ID |

**响应参数：**

| 字段 | 类型 | 说明 |
|------|------|------|
| available | bool | 代理是否可用（true/false） |

---

### 3.5 关闭代理实例

| 项目 | 说明 |
|------|------|
| 方法 | `POST` |
| 路径 | `/close` |
| Content-Type | `application/json` |

**请求体参数：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | `/test` 返回的实例 ID |

**响应参数：**

| 字段 | 类型 | 说明 |
|------|------|------|
| success | bool | 是否关闭成功 |
| error | string | 失败时错误信息（如 instance not found） |

---

## 四、测试脚本

将 `BASE` 改为你的服务地址（本机可用 `http://127.0.0.1:8080`），按顺序执行即可。

```bash
#!/bin/bash
BASE="http://127.0.0.1:8080"

# 1. 健康检查
echo "=== 1. 健康检查 ==="
curl -s "$BASE/health" | jq .

# 2. 测试代理（创建实例，替换为你的 SSR 参数）
echo ""
echo "=== 2. 测试代理（创建实例）==="
RESP=$(curl -s -X POST "$BASE/test" \
  -H "Content-Type: application/json" \
  -d '{
    "config": {
      "server_ip": "45.58.47.37",
      "server_port": 19000,
      "password": "19000",
      "method": "aes-256-cfb",
      "protocol": "origin",
      "obfs": "plain"
    }
  }')
echo "$RESP" | jq .

# 从响应中取出 instance_id（需安装 jq）
INSTANCE_ID=$(echo "$RESP" | jq -r '.instance_id')
echo "instance_id: $INSTANCE_ID"

# 3. 检查实例是否可用
echo ""
echo "=== 3. 检查实例是否可用 ==="
curl -s -X POST "$BASE/check" \
  -H "Content-Type: application/json" \
  -d "{\"instance_id\": \"$INSTANCE_ID\"}" | jq .

# 4. 通过代理发 HTTP 请求（会临时起新实例，用完即关）
echo ""
echo "=== 4. 通过代理发 HTTP 请求 ==="
curl -s -X POST "$BASE/request" \
  -H "Content-Type: application/json" \
  -d '{
    "config": {
      "server_ip": "45.58.47.37",
      "server_port": 19000,
      "password": "19000",
      "method": "aes-256-cfb",
      "protocol": "origin",
      "obfs": "plain"
    },
    "url": "https://api.ipify.org",
    "method": "GET",
    "headers": {"User-Agent": "ssr-agent"},
    "body": ""
  }' | jq .

# 5. 关闭实例
echo ""
echo "=== 5. 关闭实例 ==="
curl -s -X POST "$BASE/close" \
  -H "Content-Type: application/json" \
  -d "{\"instance_id\": \"$INSTANCE_ID\"}" | jq .
```

**无 jq 时用纯 curl 示例：**

```bash
# 健康检查
curl -s http://127.0.0.1:8080/health

# 测试代理
curl -X POST http://127.0.0.1:8080/test \
  -H "Content-Type: application/json" \
  -d '{"config":{"server_ip":"45.58.47.37","server_port":19000,"password":"19000","method":"aes-256-cfb","protocol":"origin","obfs":"plain"}}'

# 检查实例（替换 <instance_id>）
curl -X POST http://127.0.0.1:8080/check \
  -H "Content-Type: application/json" \
  -d '{"instance_id":"<instance_id>"}'

# 关闭实例（替换 <instance_id>）
curl -X POST http://127.0.0.1:8080/close \
  -H "Content-Type: application/json" \
  -d '{"instance_id":"<instance_id>"}'
```

---

## 五、使用返回的 SOCKS5 代理

`/test` 成功后会返回 `proxy_addr`（如 `127.0.0.1:1081`），该地址为 **SOCKS5 代理**。

- **本机使用**：浏览器/系统代理或应用配置 SOCKS5 为 `127.0.0.1`，端口为 `proxy_addr` 中的端口。
- **外网使用**：将主机改为本服务所在服务器的公网 IP，端口不变；并确保防火墙/安全组放行该端口。

**curl 直连 SOCKS5 示例：**

```bash
curl -x socks5://127.0.0.1:1081 https://www.google.com
```

---

## 六、附录：加密方式与协议/混淆示例

| 类型 | 常见取值 |
|------|----------|
| method | `aes-256-cfb`、`chacha20`、`chacha20-ietf`、`rc4-md5` 等 |
| protocol | `origin`、`auth_chain_a` 等（SSR） |
| obfs | `plain`、`tls1.2_ticket_auth` 等（SSR） |

纯 SS 节点一般使用 `protocol: "origin"`、`obfs: "plain"`。
