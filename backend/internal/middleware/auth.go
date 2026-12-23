package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"nexusedu/backend/internal/pkg/response"
)

type Claims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"username"`
	RealName string `json:"real_name"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateToken(secret string, uid int64, username, realName, role string) (string, error) {
	claims := Claims{
		UserID:   uid,
		Username: username,
		RealName: realName,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(72 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func JWTAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if auth == "" {
			// Support token via query for SSE EventSource if needed
			if q := c.Query("token"); q != "" {
				auth = "Bearer " + q
			}
		}
		if !strings.HasPrefix(auth, "Bearer ") {
			response.Unauthorized(c, "请先登录")
			c.Abort()
			return
		}
		tokenStr := strings.TrimPrefix(auth, "Bearer ")
		token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			response.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}
		claims, ok := token.Claims.(*Claims)
		if !ok {
			response.Unauthorized(c, "无效的身份凭证")
			c.Abort()
			return
		}
		c.Set("uid", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("real_name", claims.RealName)
		c.Set("role", claims.Role)
		c.Next()
	}
}

func RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		roleStr, _ := role.(string)
		if !allowed[roleStr] {
			response.Forbidden(c, "当前角色无权访问此功能")
			c.Abort()
			return
		}
		c.Next()
	}
}

func CurrentUserID(c *gin.Context) int64 {
	v, _ := c.Get("uid")
	id, _ := v.(int64)
	return id
}

func CurrentRole(c *gin.Context) string {
	v, _ := c.Get("role")
	r, _ := v.(string)
	return r
}

// NoLoginRoleContext enables direct passwordless role switching via X-Nexus-Role header
// (admin | teacher | consultant), while still honoring a valid JWT Bearer token if present.
func NoLoginRoleContext(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			tokenStr := strings.TrimPrefix(auth, "Bearer ")
			if token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
				return []byte(secret), nil
			}); err == nil && token.Valid {
				if claims, ok := token.Claims.(*Claims); ok {
					c.Set("uid", claims.UserID)
					c.Set("username", claims.Username)
					c.Set("real_name", claims.RealName)
					c.Set("role", claims.Role)
					c.Next()
					return
				}
			}
		}

		role := strings.ToLower(strings.TrimSpace(c.GetHeader("X-Nexus-Role")))
		if role != "admin" && role != "teacher" && role != "consultant" {
			role = "admin"
		}
		var uid int64 = 1
		realName := "管理员"
		switch role {
		case "teacher":
			uid = 2
			realName = "教师端"
		case "consultant":
			uid = 3
			realName = "顾问端"
		}
		if customName := strings.TrimSpace(c.GetHeader("X-Nexus-User-Name")); customName != "" {
			realName = customName
		}
		c.Set("uid", uid)
		c.Set("username", role)
		c.Set("real_name", realName)
		c.Set("role", role)
		c.Next()
	}
}

func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-Nexus-Role, X-Nexus-User-Name")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
