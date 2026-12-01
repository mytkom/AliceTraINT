package auth

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestAuth(t *testing.T) (*AuthServiceMock, http.Handler) {
	t.Helper()
	users := repository.NewMockUserRepository()
	users.On("GetByID").Return(&models.User{Username: "user1"}, nil)
	a := MockAuthService(users)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", a.LoginHandler)
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		user, err := a.GetAuthorizedUser(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(user.Username))
	})
	return a, a.LoadAndSave(mux)
}

func sessionCookie(t *testing.T, rr *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rr.Result().Cookies() {
		if cookie.Name == SessionCookieName {
			return cookie
		}
	}
	return nil
}

func TestSessions_LoginRenewsTokenAndAuthorizes(t *testing.T) {
	_, handler := newTestAuth(t)

	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest("GET", "/me", nil))
	assert.Equal(t, http.StatusUnauthorized, anonymous.Code)
	assert.Nil(t, sessionCookie(t, anonymous), "reading a session must not create one")

	planted := &http.Cookie{Name: SessionCookieName, Value: "planted-token"}
	login := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/login?userId=2", nil)
	req.AddCookie(planted)
	handler.ServeHTTP(login, req)
	require.Equal(t, http.StatusFound, login.Code)
	cookie := sessionCookie(t, login)
	require.NotNil(t, cookie)
	assert.NotEqual(t, planted.Value, cookie.Value)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, 3600, cookie.MaxAge)

	me := httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/me", nil)
	req.AddCookie(cookie)
	handler.ServeHTTP(me, req)
	assert.Equal(t, http.StatusOK, me.Code)
	assert.Equal(t, "user1", me.Body.String())
}

// The previous store read its session map without a lock, and concurrent
// sign-ins and reads crashed the process. Run with -race.
func TestSessions_ConcurrentRequests(t *testing.T) {
	a, handler := newTestAuth(t)
	token, err := a.NewSession(1)
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest("GET", "/login", nil))
			assert.Equal(t, http.StatusFound, rr.Code)
		}()
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/me", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusOK, rr.Code)
		}()
	}
	wg.Wait()
}
