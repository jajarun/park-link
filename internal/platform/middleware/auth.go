package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/user"
)

const currentUserKey = "currentUser"

// Auth bundles the dependencies needed to authenticate requests.
type Auth struct {
	jwt   *pjwt.Manager
	users *user.UserRepository
}

func NewAuth(jm *pjwt.Manager, users *user.UserRepository) *Auth {
	return &Auth{jwt: jm, users: users}
}

// RequireAuth rejects requests without a valid bearer token or for frozen users,
// and stores the loaded *user.User in the context.
func (a *Auth) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(h, prefix) {
			httpx.Error(c, httpx.Unauthorized("missing_token", "missing bearer token"))
			c.Abort()
			return
		}
		uid, err := a.jwt.Parse(strings.TrimPrefix(h, prefix))
		if err != nil {
			httpx.Error(c, httpx.Unauthorized("invalid_token", "invalid or expired token"))
			c.Abort()
			return
		}
		u, err := a.users.FindByID(uid)
		if err != nil {
			httpx.Error(c, err)
			c.Abort()
			return
		}
		if u == nil {
			httpx.Error(c, httpx.Unauthorized("invalid_token", "user not found"))
			c.Abort()
			return
		}
		if u.Status == user.StatusFrozen {
			httpx.Error(c, httpx.Forbidden("account_frozen", "account is frozen"))
			c.Abort()
			return
		}
		c.Set(currentUserKey, u)
		c.Next()
	}
}

// RequireRole must be chained after RequireAuth.
func (a *Auth) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil || !u.HasRole(role) {
			httpx.Error(c, httpx.Forbidden("forbidden", "insufficient permissions"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// CurrentUser returns the authenticated user, or nil if RequireAuth did not run.
func CurrentUser(c *gin.Context) *user.User {
	v, ok := c.Get(currentUserKey)
	if !ok {
		return nil
	}
	u, _ := v.(*user.User)
	return u
}
