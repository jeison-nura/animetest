package app

import (
	"context"
	"errors"
	"time"

	"mnglib/auth/internal/domain"
)

// Tx is a minimal transaction boundary used by the application layer.
// It abstracts pgx.Tx so the service layer stays testable without a database.
type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context)
}

type UserRepo interface {
	Create(ctx context.Context, user *domain.User) error
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByID(ctx context.Context, id string) (*domain.User, error)
	WithTx(Tx) UserRepo
}

type RefreshRepo interface {
	Create(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	FindActive(ctx context.Context, tokenHash string) (*RefreshToken, error)
	Revoke(ctx context.Context, tokenID string) error
	RevokeAllForUser(ctx context.Context, userID string) error
	BeginTx(ctx context.Context) (Tx, error)
	WithTx(Tx) RefreshRepo
}

type RefreshToken struct {
	ID        string
	UserID    string
	ExpiresAt time.Time
}

type Hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, hash string) (bool, error)
}

type TokenIssuer interface {
	Issue(ctx context.Context, claims domain.AccessTokenClaims) (token string, expiresAt time.Time, err error)
	JWKSJSON() []byte
}

type Service struct {
	users      UserRepo
	refresh    RefreshRepo
	hasher     Hasher
	issuer     TokenIssuer
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
	logins     *loginLimiter
}

func NewService(
	users UserRepo,
	refresh RefreshRepo,
	hasher Hasher,
	issuer TokenIssuer,
	accessTTL time.Duration,
	refreshTTL time.Duration,
) *Service {
	return &Service{
		users:      users,
		refresh:    refresh,
		hasher:     hasher,
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		now:        time.Now,
		logins:     newLoginLimiter(),
	}
}

func (s *Service) Register(ctx context.Context, email, username, password string) (domain.PublicUser, error) {
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return domain.PublicUser{}, err
	}

	user := &domain.User{
		Email:        normalizeEmail(email),
		Username:     username,
		PasswordHash: hash,
		CreatedAt:    s.now(),
	}

	if err := s.users.Create(ctx, user); err != nil {
		return domain.PublicUser{}, err
	}

	return user.Public(), nil
}

func (s *Service) Login(ctx context.Context, email, password string) (domain.TokenPair, error) {
	email = normalizeEmail(email)
	if len(email) > 254 {
		return domain.TokenPair{}, domain.ErrInvalidCredentials
	}
	ip := ClientIP(ctx)
	if !s.logins.reserve(email, ip, s.now()) {
		return domain.TokenPair{}, domain.ErrTooManyAttempts
	}

	user, err := s.users.GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrInvalidCredentials) {
		s.logins.release(email, ip)
		return domain.TokenPair{}, err
	}

	// Unknown emails are verified too (empty hash), so they take as long and
	// fail the same way: the response must not say whether an account exists.
	found := err == nil && user != nil
	var passwordHash string
	if found {
		passwordHash = user.PasswordHash
	}
	ok, err := s.hasher.Verify(ctx, password, passwordHash)
	if err != nil {
		s.logins.release(email, ip)
		return domain.TokenPair{}, err
	}
	if !ok || !found {
		return domain.TokenPair{}, domain.ErrInvalidCredentials
	}
	s.logins.reset(email, ip)

	return s.issuePair(ctx, s.refresh, user)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (domain.TokenPair, error) {
	tokenHash := hashRefreshToken(refreshToken)

	tx, err := s.refresh.BeginTx(ctx)
	if err != nil {
		return domain.TokenPair{}, err
	}
	defer tx.Rollback(ctx)

	refreshRepo := s.refresh.WithTx(tx)
	userRepo := s.users.WithTx(tx)

	current, err := refreshRepo.FindActive(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrRefreshReuse) && current != nil {
			if revErr := refreshRepo.RevokeAllForUser(ctx, current.UserID); revErr != nil {
				return domain.TokenPair{}, revErr
			}
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return domain.TokenPair{}, commitErr
			}
			return domain.TokenPair{}, domain.ErrRefreshReuse
		}
		return domain.TokenPair{}, err
	}

	if err := refreshRepo.Revoke(ctx, current.ID); err != nil {
		return domain.TokenPair{}, err
	}

	user, err := userRepo.GetByID(ctx, current.UserID)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		return domain.TokenPair{}, domain.ErrInvalidRefresh
	}
	if err != nil {
		return domain.TokenPair{}, err
	}

	pair, err := s.issuePair(ctx, refreshRepo, user)
	if err != nil {
		return domain.TokenPair{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.TokenPair{}, err
	}

	return pair, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	tokenHash := hashRefreshToken(refreshToken)

	current, err := s.refresh.FindActive(ctx, tokenHash)
	// An unknown or already revoked token means there is no session to end.
	if errors.Is(err, domain.ErrInvalidRefresh) || errors.Is(err, domain.ErrRefreshReuse) {
		return nil
	}
	if err != nil {
		return err
	}

	return s.refresh.Revoke(ctx, current.ID)
}

func (s *Service) JWKS() []byte {
	return s.issuer.JWKSJSON()
}

func (s *Service) issuePair(ctx context.Context, refresh RefreshRepo, user *domain.User) (domain.TokenPair, error) {
	refreshToken, err := generateRefreshToken()
	if err != nil {
		return domain.TokenPair{}, err
	}

	refreshExpires := s.now().Add(s.refreshTTL)
	if err := refresh.Create(ctx, user.ID, hashRefreshToken(refreshToken), refreshExpires); err != nil {
		return domain.TokenPair{}, err
	}

	access, expiresAt, err := s.issuer.Issue(ctx, domain.AccessTokenClaims{
		Subject:  user.ID,
		Email:    user.Email,
		Username: user.Username,
	})
	if err != nil {
		return domain.TokenPair{}, err
	}

	return domain.TokenPair{
		AccessToken:  access,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresAt:    expiresAt,
		User:         user.Public(),
	}, nil
}
