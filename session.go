package funcy

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"

	ll "github.com/grimdork/loglines"
	"golang.org/x/crypto/bcrypt"
)

const (
	getPasswordSQL      = `select password from users where name = $1;`
	getAdminPasswordSQL = `select password from users where name = $1 and admin = true;`
	insertSessionSQL    = `insert into sessions (user_id, token, expires_at)
select id, $2, now() + interval '1 day'
from users where name = $1;
`
	insertAdminSessionSQL = `insert into admin_sessions (user_id, token, expires_at)
select id, $2, now() + interval '1 day'
from users where name = $1;
`
	updateSessionSQL = `update sessions
set expires_at = now() + interval '1 day'
where user_id in (select id from users where name = $1)
	and token = $2
	and expires_at > now();
`
	updateAdminSessionSQL = `update admin_sessions
set expires_at = now() + interval '1 day'
where user_id in (select id from users where name = $1)
	and token = $2
	and expires_at > now();
`
	validateSessionSQL = `select 1 from sessions s
join users u on s.user_id = u.id
where u.name = $1 and s.token = $2 and s.expires_at > now();
`
	validateAdminSessionSQL = `select 1 from admin_sessions s
join users u on s.user_id = u.id
where u.name = $1 and u.admin = true and s.token = $2 and s.expires_at > now();
`
	deleteSessionTokenSQL = `delete from sessions
where user_id in (select id from users where name = $1) and token = $2;
`
	deleteAdminSessionTokenSQL = `delete from admin_sessions
where user_id in (select id from users where name = $1) and token = $2;
`
	purgeExpiredUserSessionsSQL = `delete from sessions
where user_id in (select id from users where name = $1) and expires_at <= now();
`
	purgeExpiredAdminSessionsSQL = `delete from admin_sessions
where user_id in (select id from users where name = $1) and expires_at <= now();
`
	invalidateUserSessionsSQL  = `delete from sessions where user_id in (select id from users where name = $1);`
	invalidateAdminSessionsSQL = `delete from admin_sessions where user_id in (select id from users where name = $1);`
)

// dummyBcryptHash is compared when a user lookup fails to mitigate timing-based user enumeration.
var dummyBcryptHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Authenticate verifies the user's password and creates a new session if valid.
// When asAdmin is true, authentication succeeds only if the user is an administrator.
func (cl *Client) Authenticate(username, password string, asAdmin bool) bool {
	if cl == nil || cl.Conn == nil || username == "" || password == "" {
		return false
	}

	ctx := cl.ctx()
	var hashedPassword string
	sql := getPasswordSQL
	if asAdmin {
		sql = getAdminPasswordSQL
	}
	err := cl.Conn.QueryRow(ctx, sql, username).Scan(&hashedPassword)
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
		ll.Msg("Failed to get password: %s", err.Error())
		return false
	}

	err = bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
	if err != nil {
		ll.Msg("Password mismatch: %s", err.Error())
		return false
	}

	token := GenerateToken(username)
	tokenHash := hashToken(token)

	purgeSQL := purgeExpiredUserSessionsSQL
	insertSQL := insertSessionSQL
	if asAdmin {
		purgeSQL = purgeExpiredAdminSessionsSQL
		insertSQL = insertAdminSessionSQL
	}
	_, _ = cl.Conn.Exec(ctx, purgeSQL, username)

	_, err = cl.Conn.Exec(ctx, insertSQL, username, tokenHash)
	if err != nil {
		ll.Msg("Failed to create session: %s", err.Error())
		return false
	}

	cl.SetCookie("username", username)
	cl.SetCookie("token", token)
	return true
}

// IsAuthenticated reports whether the current request carries a valid, unexpired session.
func (cl *Client) IsAuthenticated(asAdmin bool) bool {
	if cl == nil || cl.Conn == nil {
		return false
	}

	username := cl.GetCookie("username")
	token := cl.GetCookie("token")
	if username == "" || token == "" {
		return false
	}

	sql := validateSessionSQL
	if asAdmin {
		sql = validateAdminSessionSQL
	}
	var valid int
	err := cl.Conn.QueryRow(cl.ctx(), sql, username, hashToken(token)).Scan(&valid)
	if err != nil || valid != 1 {
		return false
	}

	if asAdmin {
		cl.UpdateAdminSession(username)
	} else {
		cl.UpdateSession(username)
	}
	return true
}

// IsAdmin reports whether the current request has a valid administrator session.
func (cl *Client) IsAdmin() bool {
	return cl.IsAuthenticated(true)
}

// CheckAdmin reports whether the named user has the admin flag set in the database.
// It does not authenticate the current request; use IsAdmin for request authorisation.
func (cl *Client) CheckAdmin(username string) bool {
	if cl == nil || cl.Conn == nil || username == "" {
		return false
	}

	var admin bool
	err := cl.Conn.QueryRow(cl.ctx(), `select admin from users where name = $1`, username).Scan(&admin)
	if err != nil {
		return false
	}

	return admin
}

// InvalidateSessions removes all user sessions for the given username.
func (cl *Client) InvalidateSessions(username string) {
	if cl == nil || cl.Conn == nil || username == "" {
		return
	}

	_, err := cl.Conn.Exec(cl.ctx(), invalidateUserSessionsSQL, username)
	if err != nil {
		ll.Msg("Failed to invalidate user sessions: %s", err.Error())
	}
}

// InvalidateAdminSessions removes all administrator sessions for the given username.
func (cl *Client) InvalidateAdminSessions(username string) {
	if cl == nil || cl.Conn == nil || username == "" {
		return
	}

	_, err := cl.Conn.Exec(cl.ctx(), invalidateAdminSessionsSQL, username)
	if err != nil {
		ll.Msg("Failed to invalidate admin sessions: %s", err.Error())
	}
}

// SetCookie writes a secure, HttpOnly session cookie to the HTTP response.
func (cl *Client) SetCookie(name, value string) {
	if cl == nil || cl.W == nil {
		return
	}

	http.SetCookie(cl.W, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   os.Getenv("DOMAIN"),
		MaxAge:   86400,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie expires the named cookie in the HTTP response.
func (cl *Client) ClearCookie(name string) {
	if cl == nil || cl.W == nil {
		return
	}

	http.SetCookie(cl.W, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Domain:   os.Getenv("DOMAIN"),
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSession revokes the current session token in the database and clears the session cookies.
func (cl *Client) ClearSession() {
	if cl == nil {
		return
	}

	if cl.Conn != nil {
		username := cl.GetCookie("username")
		token := cl.GetCookie("token")
		if username != "" && token != "" {
			ctx := cl.ctx()
			tokenHash := hashToken(token)
			_, _ = cl.Conn.Exec(ctx, deleteSessionTokenSQL, username, tokenHash)
			_, _ = cl.Conn.Exec(ctx, deleteAdminSessionTokenSQL, username, tokenHash)
		}
	}

	cl.ClearCookie("username")
	cl.ClearCookie("token")
}

// GetCookie returns the value of the named cookie from the HTTP request, or an empty string if absent.
func (cl *Client) GetCookie(name string) string {
	if cl == nil || cl.R == nil {
		return ""
	}

	cookie, err := cl.R.Cookie(name)
	if err == nil {
		return cookie.Value
	}

	return ""
}

// SetHeader sets an HTTP response header.
func (cl *Client) SetHeader(name, value string) {
	if cl == nil || cl.W == nil {
		return
	}
	cl.W.Header().Set(name, value)
}

// Redirect sends an HTTP redirect response to url with the given status code.
func (cl *Client) Redirect(url string, code int) {
	if cl == nil || cl.W == nil || cl.R == nil {
		return
	}
	http.Redirect(cl.W, cl.R, url, code)
}

// UpdateSession extends the expiry of the current user session and refreshes its cookies.
func (cl *Client) UpdateSession(username string) {
	cl.extendSession(username, updateSessionSQL)
}

// UpdateAdminSession extends the expiry of the current administrator session and refreshes its cookies.
func (cl *Client) UpdateAdminSession(username string) {
	cl.extendSession(username, updateAdminSessionSQL)
}

func (cl *Client) extendSession(username, sql string) {
	if cl == nil || cl.Conn == nil || username == "" {
		return
	}

	token := cl.GetCookie("token")
	if token == "" {
		return
	}

	tag, err := cl.Conn.Exec(cl.ctx(), sql, username, hashToken(token))
	if err != nil {
		ll.Msg("Failed to update session: %s", err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		return
	}

	cl.SetCookie("username", username)
	cl.SetCookie("token", token)
}
