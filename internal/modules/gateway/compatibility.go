package gateway

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

// Only public inference and discovery routes have unversioned shortcuts.
var clientPaths = map[string]string{
	"/models":           "GET",
	"/chat/completions": "POST",
	"/responses":        "POST",
	"/completions":      "POST",
	"/embeddings":       "POST",
}

func clientPath(c *gin.Context) string {
	path := c.Param("path")
	if path == "" {
		path = c.FullPath()
	}
	// Normalize one duplicate version and boundary slashes without resolving
	// dot segments or modifying any resource identifier.
	candidate := strings.TrimPrefix(path, "/")
	candidate = strings.TrimPrefix(candidate, "/")
	candidate = strings.TrimPrefix(candidate, "v1/")
	candidate = "/" + strings.TrimSuffix(candidate, "/")
	if clientPaths[candidate] == c.Request.Method {
		return candidate
	}
	return path
}

func missing(c *gin.Context, code, message string) {
	id := domain.From(c.Request.Context()).RequestID
	c.Set("error_code", code)
	c.AbortWithStatusJSON(404, gin.H{"error": gin.H{
		"code": code, "type": "invalid_request_error", "message": message + "（请求 ID " + id + "）",
	}})
}
