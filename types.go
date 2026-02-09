package main

type SSRConfig struct {
	ServerIP   string `json:"server_ip"`
	ServerPort int    `json:"server_port"`
	Password   string `json:"password"`
	Method     string `json:"method"`
	Protocol   string `json:"protocol"` // e.g., "origin", "auth_chain_a"
	Obfs       string `json:"obfs"`     // e.g., "plain", "tls1.2_ticket_auth"
}

type TestRequest struct {
	Config SSRConfig `json:"config"`
}

type TestResponse struct {
	Success    bool   `json:"success"`
	ExitIP     string `json:"exit_ip,omitempty"`
	LatencyMs  int64  `json:"latency_ms,omitempty"`
	Error      string `json:"error,omitempty"`
	ProxyAddr  string `json:"proxy_addr,omitempty"`  // 返回的 socks5 地址，例如 127.0.0.1:11001
	InstanceID string `json:"instance_id,omitempty"` // 代理实例 ID，用于关闭
}

type ProxyRequest struct {
	Config  SSRConfig         `json:"config"`
	URL     string            `json:"url"`
	Method  string            `json:"method"` // GET, POST, etc.
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

type ProxyResponse struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}
