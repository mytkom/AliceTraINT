package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	jose "gopkg.in/square/go-jose.v2"
	"gopkg.in/square/go-jose.v2/jwt"
)

// fakeSSO serves the discovery document, keys and token endpoint that the
// OIDC client uses, and issues an ID token for one CERN person.
func fakeSSO(t *testing.T) *httptest.Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "test"}}, nil)
	require.NoError(t, err)

	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": server.URL, "authorization_endpoint": server.URL + "/auth",
			"token_endpoint": server.URL + "/token", "jwks_uri": server.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		claims := map[string]any{
			"iss": server.URL, "aud": "client", "sub": "person", "exp": time.Now().Add(time.Minute).Unix(),
			"iat": time.Now().Unix(), "cern_person_id": "123", "preferred_username": "user1",
			"given_name": "Ada", "family_name": "Lovelace", "email": "ada@example.com",
		}
		idToken, err := jwt.Signed(signer).Claims(claims).CompactSerialize()
		require.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": idToken})
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestAuthService_SignsInThroughCERNSSO(t *testing.T) {
	sso := fakeSSO(t)
	t.Setenv("CERN_REALM_URL", sso.URL)
	t.Setenv("CERN_CLIENT_ID", "client")
	t.Setenv("CERN_CLIENT_SECRET", "secret")
	t.Setenv("CERN_REDIRECT_URL", "http://app.example/callback")

	users := repository.NewMockUserRepository()
	users.On("GetByCernPersonId").Return((*models.User)(nil), assert.AnError)
	users.On("Create", mock.Anything).Run(func(args mock.Arguments) {
		user := args.Get(0).(*models.User)
		assert.Equal(t, "user1", user.Username)
		user.ID = 7
	}).Return(nil)
	users.On("GetByID").Return(&models.User{Username: "user1"}, nil)
	a := NewAuthService(users)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", a.LoginHandler)
	mux.HandleFunc("GET /callback", a.CallbackHandler)
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		if _, err := a.GetAuthorizedUser(w, r); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
		}
	})
	handler := a.LoadAndSave(mux)
	serve := func(target string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", target, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	startLogin := func() (string, *http.Cookie) {
		login := serve("/login", nil)
		require.Equal(t, http.StatusFound, login.Code)
		redirect, err := url.Parse(login.Header().Get("Location"))
		require.NoError(t, err)
		require.NotEmpty(t, redirect.Query().Get("state"))
		require.NotNil(t, sessionCookie(t, login))
		return redirect.Query().Get("state"), sessionCookie(t, login)
	}

	_, cookie := startLogin()
	assert.Equal(t, http.StatusBadRequest, serve("/callback?code=code&state=wrong", cookie).Code)
	state, cookie := startLogin()
	callback := serve("/callback?code=code&state="+state, cookie)
	require.Equal(t, http.StatusFound, callback.Code, callback.Body.String())
	signedIn := sessionCookie(t, callback)
	require.NotNil(t, signedIn)
	assert.NotEqual(t, cookie.Value, signedIn.Value)

	assert.Equal(t, http.StatusOK, serve("/me", signedIn).Code)
	assert.Equal(t, http.StatusUnauthorized, serve("/me", cookie).Code)
	// The state is used once.
	assert.Equal(t, http.StatusBadRequest, serve("/callback?code=code&state="+state, signedIn).Code)
	users.AssertNumberOfCalls(t, "Create", 1)
}
