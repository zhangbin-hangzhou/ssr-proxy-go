package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// 测试代理
	r.POST("/test", func(c *gin.Context) {
		var req TestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON"})
			return
		}

		// 设置默认值
		if req.Config.Protocol == "" {
			req.Config.Protocol = "origin"
		}
		if req.Config.Obfs == "" {
			req.Config.Obfs = "plain"
		}

		result := testSSR(req.Config)
		c.JSON(http.StatusOK, result)
	})

	// 代理请求
	r.POST("/request", func(c *gin.Context) {
		var req ProxyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON"})
			return
		}

		if req.Config.Protocol == "" {
			req.Config.Protocol = "origin"
		}
		if req.Config.Obfs == "" {
			req.Config.Obfs = "plain"
		}
		if req.Method == "" {
			req.Method = "GET"
		}

		result := requestViaSSR(req.Config, req.URL, req.Method, req.Headers, req.Body)
		c.JSON(http.StatusOK, result)
	})

	// 通过 instance_id 查询代理是否可用
	r.POST("/check", func(c *gin.Context) {
		var req struct {
			InstanceID string `json:"instance_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.InstanceID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid instance_id"})
			return
		}
		available := CheckInstanceAvailable(req.InstanceID)
		c.JSON(http.StatusOK, gin.H{"available": available})
	})

	// 关闭 SSR 代理实例
	r.POST("/close", func(c *gin.Context) {
		var req struct {
			InstanceID string `json:"instance_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.InstanceID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid instance_id"})
			return
		}

		if err := stopSSRInstance(req.InstanceID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "ts": time.Now().Unix()})
	})

	r.Run(":8080") // 监听 0.0.0.0:8080
}
