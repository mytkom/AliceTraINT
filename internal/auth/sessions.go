package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
)

// SessionCookieName is the cookie that carries the session token.
const SessionCookieName = "gosessionid"

const loggedUserIDKey = "loggedUserId"

var errNotLoggedIn = errors.New("user not logged in")

// sessions keeps the signed-in user's ID in an in-memory session store that
// is safe for concurrent requests. Both auth services share it.
type sessions struct {
	manager  *scs.SessionManager
	userRepo repository.UserRepository
}

func newSessions(userRepo repository.UserRepository) sessions {
	manager := scs.New()
	manager.Cookie.Name = SessionCookieName
	// A sign-in lasts one hour, as it did with the previous session store.
	manager.Lifetime = time.Hour
	return sessions{manager: manager, userRepo: userRepo}
}

// LoadAndSave loads the session for each request and saves changes to it.
// Wrap the whole router with it.
func (s sessions) LoadAndSave(next http.Handler) http.Handler {
	return s.manager.LoadAndSave(next)
}

func (s sessions) GetAuthorizedUser(w http.ResponseWriter, r *http.Request) (*models.User, error) {
	id, ok := s.manager.Get(r.Context(), loggedUserIDKey).(uint)
	if !ok {
		return nil, errNotLoggedIn
	}
	return s.userRepo.GetByID(id)
}

// logUser signs the user in. A new token prevents session fixation.
func (s sessions) logUser(ctx context.Context, userID uint) error {
	if err := s.manager.RenewToken(ctx); err != nil {
		return err
	}
	s.manager.Put(ctx, loggedUserIDKey, userID)
	return nil
}
