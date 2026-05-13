package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
)

// CurrentUserKey is the gin context key under which RequireAuth stores the
// authenticated user. Handlers in other packages can use this to retrieve it
// without creating an import cycle.
const CurrentUserKey = "currentUser"

// AuthUser is the minimal interface that the middleware needs from a user record.
// Any concrete user type that implements these three methods can be stored in
// the gin context and later retrieved via CurrentUser[T].
type AuthUser interface {
	GetID() uint
	GetStatus() string
	HasRole(role string) bool
}

// UserFinder is a function that looks up a user by ID and returns an AuthUser.
// Callers wrap their concrete repository/service to satisfy this type.
type UserFinder func(id uint) (AuthUser, error)

// Auth bundles the JWT manager and the user-finder needed to authenticate
// incoming requests.
type Auth struct {
	jwt    *pjwt.Manager
	finder UserFinder
}

// NewAuth constructs an Auth middleware helper.
func NewAuth(jm *pjwt.Manager, finder UserFinder) *Auth {
	return &Auth{jwt: jm, finder: finder}
}

// RequireAuth rejects requests that lack a valid bearer token or belong to
// frozen accounts. It stores the AuthUser in the gin context.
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
		u, err := a.finder(uid)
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
		if u.GetStatus() == "frozen" {
			httpx.Error(c, httpx.Forbidden("account_frozen", "account is frozen"))
			c.Abort()
			return
		}
		c.Set(CurrentUserKey, u)
		c.Next()
	}
}

// RequireRole must be chained after RequireAuth. It rejects users that do not
// possess the given role.
func (a *Auth) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := currentAuthUser(c)
		if u == nil || !u.HasRole(role) {
			httpx.Error(c, httpx.Forbidden("forbidden", "insufficient permissions"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// currentAuthUser retrieves the AuthUser stored by RequireAuth, or nil.
func currentAuthUser(c *gin.Context) AuthUser {
	v, ok := c.Get(CurrentUserKey)
	if !ok {
		return nil
	}
	u, _ := v.(AuthUser)
	return u
}
