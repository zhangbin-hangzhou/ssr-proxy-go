package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

const (
	dockerImage         = "ghcr.io/jorben/ssr-local:latest"
	containerNamePrefix = "ssr-agent-"
	defaultPort         = 1080
)

// 单个 SSR 本地代理实例（通过 Docker 启动的 ss-local）
type SSRInstance struct {
	ID            string
	ContainerName string
	ProxyAddr     string    // 例如 "127.0.0.1:11001"
	CreatedAt     time.Time // 可选：做清理策略用
}

// 全局实例表，便于通过接口关闭
var (
	ssrInstances   = make(map[string]*SSRInstance)
	ssrInstancesMu sync.Mutex
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

func newInstanceID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), rand.Intn(100000))
}

func findFreePort(start int) int {
	for port := start; port <= 65535; port++ {
		conn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			conn.Close()
			return port
		}
	}
	panic("no free port")
}

// 启动一个 SSR 容器实例（ss-local），并注册到全局表
func startSSR(config SSRConfig, localPort int) (*SSRInstance, error) {
	if localPort == 0 {
		localPort = findFreePort(defaultPort)
	}

	portStr := strconv.Itoa(localPort)

	id := newInstanceID()
	containerName := containerNamePrefix + id

	// 1. 生成临时配置文件（对应 /etc/ssr-config.json）
	cfg := map[string]interface{}{
		"local_address":  "0.0.0.0",
		"local_port":     1080,
		"server":         config.ServerIP,
		"server_port":    config.ServerPort,
		"password":       config.Password,
		"method":         config.Method,
		"protocol":       config.Protocol,
		"protocol_param": "",
		"obfs":           config.Obfs,
		"obfs_param":     "",
		"fast_open":      true,
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("marshal config: %w", err)
	}

	tmpFile, err := os.CreateTemp("", "ssr-config-*.json")
	if err != nil {
		return nil, fmt.Errorf("create temp config: %w", err)
	}
	cfgPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("write temp config: %w", err)
	}
	tmpFile.Close()

	// 2. 通过 docker run 启动 ss-local
	// docker run -d --name <containerName> -p <port>:1080 -v <cfgPath>:/etc/ssr-config.json IMAGE ss-local -c /etc/ssr-config.json
	args := []string{
		"run", "-d",
		"--name", containerName,
		"-p", portStr + ":1080",
		"-v", cfgPath + ":/etc/ssr-config.json",
		dockerImage,
		"ss-local", "-c", "/etc/ssr-config.json",
	}

	cmd := exec.Command("docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("docker run failed: %v, output: %s", err, string(out))
	}

	proxyAddr := fmt.Sprintf("127.0.0.1:%s", portStr)

	inst := &SSRInstance{
		ID:            id,
		ContainerName: containerName,
		ProxyAddr:     proxyAddr,
		CreatedAt:     time.Now(),
	}

	ssrInstancesMu.Lock()
	ssrInstances[inst.ID] = inst
	ssrInstancesMu.Unlock()

	return inst, nil
}

func waitForProxy(proxyAddr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout")
		default:
			conn, err := net.DialTimeout("tcp", proxyAddr, 300*time.Millisecond)
			if err == nil {
				conn.Close()
				dialer, _ := proxy.SOCKS5("tcp", proxyAddr, nil, proxy.Direct)
				if c, err := dialer.Dial("tcp", "1.1.1.1:80"); err == nil {
					c.Close()
					return nil
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
}

func testSSR(config SSRConfig) TestResponse {
	start := time.Now()
	inst, err := startSSR(config, 0)
	if err != nil {
		return TestResponse{Success: false, Error: "启动失败: " + err.Error()}
	}

	if err := waitForProxy(inst.ProxyAddr, 12*time.Second); err != nil {
		// 代理没起来就清理实例
		_ = stopSSRInstance(inst.ID)
		return TestResponse{Success: false, Error: "代理未就绪: " + err.Error()}
	}

	// 获取出口 IP
	dialer, _ := proxy.SOCKS5("tcp", inst.ProxyAddr, nil, proxy.Direct)
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.Dial(network, addr)
			},
			TLSHandshakeTimeout: 5 * time.Second,
		},
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get("https://api.ipify.org")
	if err != nil {
		return TestResponse{Success: false, Error: "获取IP失败: " + err.Error()}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	exitIP := strings.TrimSpace(string(body))

	return TestResponse{
		Success:    true,
		ExitIP:     exitIP,
		LatencyMs:  time.Since(start).Milliseconds(),
		ProxyAddr:  inst.ProxyAddr,
		InstanceID: inst.ID,
	}
}

func requestViaSSR(config SSRConfig, url, method string, headers map[string]string, bodyStr string) ProxyResponse {
	inst, err := startSSR(config, 0)
	if err != nil {
		return ProxyResponse{
			StatusCode: 500,
			Body:       "SSR 启动失败: " + err.Error(),
		}
	}
	defer func() {
		stopSSRInstance(inst.ID)
	}()

	if err := waitForProxy(inst.ProxyAddr, 12*time.Second); err != nil {
		return ProxyResponse{
			StatusCode: 500,
			Body:       "代理未就绪: " + err.Error(),
		}
	}

	dialer, _ := proxy.SOCKS5("tcp", inst.ProxyAddr, nil, proxy.Direct)
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.Dial(network, addr)
			},
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		},
		Timeout: 30 * time.Second,
	}

	var reqBody io.Reader
	if bodyStr != "" {
		reqBody = bytes.NewBufferString(bodyStr)
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return ProxyResponse{StatusCode: 400, Body: "请求构建失败: " + err.Error()}
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return ProxyResponse{StatusCode: 502, Body: "请求失败: " + err.Error()}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	// 转换 headers
	respHeaders := make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			respHeaders[k] = v[0]
		}
	}

	return ProxyResponse{
		StatusCode: resp.StatusCode,
		Headers:    respHeaders,
		Body:       string(respBody),
	}
}

// CheckInstanceAvailable 通过 instance_id 检查代理是否可用，可用返回 true，不可用返回 false
func CheckInstanceAvailable(instanceID string) bool {
	ssrInstancesMu.Lock()
	inst, ok := ssrInstances[instanceID]
	ssrInstancesMu.Unlock()

	if !ok || inst == nil || inst.ProxyAddr == "" {
		return false
	}

	// 短超时检测：TCP + SOCKS5 连通即可
	if err := waitForProxy(inst.ProxyAddr, 3*time.Second); err != nil {
		return false
	}
	return true
}

// 对外暴露的关闭实例函数，供 HTTP 接口调用
func stopSSRInstance(id string) error {
	ssrInstancesMu.Lock()
	inst, ok := ssrInstances[id]
	if ok {
		delete(ssrInstances, id)
	}
	ssrInstancesMu.Unlock()

	if !ok {
		return fmt.Errorf("instance not found")
	}

	// 停止并删除对应容器
	if inst.ContainerName != "" {
		_ = exec.Command("docker", "stop", inst.ContainerName).Run()
		_ = exec.Command("docker", "rm", inst.ContainerName).Run()
	}

	return nil
}
