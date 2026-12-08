package auth

import (
	"context"
	"net/http"
	"os"
	"strconv"

	oidc "github.com/coreos/go-oidc"
	"github.com/google/uuid"
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"golang.org/x/oauth2"
)

type UserInfo struct {
	CernPersonId      string `json:"cern_person_id"`
	PreferredUsername string `json:"preferred_username"`
	GivenName         string `json:"given_name"`
	FamilyName        string `json:"family_name"`
	Email             string `json:"email"`
}

type IAuthService interface {
	LoginHandler(w http.ResponseWriter, r *http.Request)
	CallbackHandler(w http.ResponseWriter, r *http.Request)
	GetAuthorizedUser(w http.ResponseWriter, r *http.Request) (*models.User, error)
	LoadAndSave(next http.Handler) http.Handler
}

const oauthStateKey = "auth-state"

type AuthService struct {
	sessions
	config   *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func NewAuthService(userRepo repository.UserRepository) *AuthService {
	configURL := os.Getenv("CERN_REALM_URL")
	ctx := context.Background()

	provider, err := oidc.NewProvider(ctx, configURL)
	if err != nil {
		panic(err)
	}

	oidcConfig := &oidc.Config{
		ClientID: os.Getenv("CERN_CLIENT_ID"),
	}
	verifier := provider.Verifier(oidcConfig)

	return &AuthService{
		sessions: newSessions(userRepo),
		config: &oauth2.Config{
			ClientID:     os.Getenv("CERN_CLIENT_ID"),
			ClientSecret: os.Getenv("CERN_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("CERN_REDIRECT_URL"),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
			Endpoint:     provider.Endpoint(),
		},
		verifier: verifier,
	}
}

func (a *AuthService) LoginHandler(w http.ResponseWriter, r *http.Request) {
	// A signed-in user does not need to visit CERN SSO again.
	if _, err := a.GetAuthorizedUser(w, r); err == nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	oauthState := uuid.New().String()
	a.manager.Put(r.Context(), oauthStateKey, oauthState)
	http.Redirect(w, r, a.config.AuthCodeURL(oauthState), http.StatusFound)
}

func (a *AuthService) CallbackHandler(w http.ResponseWriter, r *http.Request) {
	state := a.manager.PopString(r.Context(), oauthStateKey)
	if state == "" || r.URL.Query().Get("state") != state {
		http.Error(w, "state did not match", http.StatusBadRequest)
		return
	}
	ctx := context.Background()

	//exchanging the code for a token
	oauth2Token, err := a.config.Exchange(ctx, r.URL.Query().Get("code"))
	if err != nil {
		http.Error(w, "Failed to exchange token: "+err.Error(), http.StatusInternalServerError)
		return
	}
	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok {
		http.Error(w, "No id_token field in oauth2 token.", http.StatusInternalServerError)
		return
	}
	idToken, err := a.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		http.Error(w, "Failed to verify ID Token: "+err.Error(), http.StatusInternalServerError)
		return
	}

	tokenClaims := &UserInfo{}
	if err := idToken.Claims(tokenClaims); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	user, err := a.userRepo.GetByCernPersonId(tokenClaims.CernPersonId)
	if err != nil {
		user = &models.User{
			CernPersonId: tokenClaims.CernPersonId,
			Username:     tokenClaims.PreferredUsername,
			FirstName:    tokenClaims.GivenName,
			FamilyName:   tokenClaims.FamilyName,
			Email:        tokenClaims.Email,
		}

		if err := a.userRepo.Create(user); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if err := a.logUser(r.Context(), user.ID); err != nil {
		http.Error(w, "Failed to set session", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusFound)
}

// AuthService without external SSO (for testing purposes)
type AuthServiceMock struct {
	sessions
}

func MockAuthService(userRepo repository.UserRepository) *AuthServiceMock {
	return &AuthServiceMock{sessions: newSessions(userRepo)}
}

// LoginHandler signs in the user given by the userId query parameter, or the
// first user.
func (a *AuthServiceMock) LoginHandler(w http.ResponseWriter, r *http.Request) {
	userId := uint64(1)
	if userIdStr := r.URL.Query().Get("userId"); userIdStr != "" {
		var err error
		userId, err = strconv.ParseUint(userIdStr, 10, 32)
		if err != nil {
			http.Error(w, "invalid userId", http.StatusBadRequest)
			return
		}
	}

	if err := a.logUser(r.Context(), uint(userId)); err != nil {
		http.Error(w, "Failed to set session", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusFound)
}

// for interface completeness
func (a *AuthServiceMock) CallbackHandler(w http.ResponseWriter, r *http.Request) {
	a.LoginHandler(w, r)
}

// NewSession returns the token of a session signed in as userID, for tests
// that send requests without visiting the login page.
func (a *AuthServiceMock) NewSession(userID uint) (string, error) {
	ctx, err := a.manager.Load(context.Background(), "")
	if err != nil {
		return "", err
	}
	a.manager.Put(ctx, loggedUserIDKey, userID)
	token, _, err := a.manager.Commit(ctx)
	return token, err
}
