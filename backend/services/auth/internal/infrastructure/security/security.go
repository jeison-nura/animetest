// Package security implements password hashing and token signing for Auth.
package security

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/argon2"

	"mnglib/auth/internal/domain"
)

// Argon2Hasher runs at most maxConcurrentHashes at once; each uses argonMemory.
type Argon2Hasher struct {
	slots chan struct{}
	wait  time.Duration // longest a request queues for a slot
}

const maxConcurrentHashes = 4

func NewArgon2Hasher() *Argon2Hasher {
	return &Argon2Hasher{slots: make(chan struct{}, maxConcurrentHashes), wait: 5 * time.Second}
}

func (h *Argon2Hasher) derive(ctx context.Context, password, salt []byte, passes, memory uint32, threads uint8, keyLen uint32) ([]byte, error) {
	timer := time.NewTimer(h.wait)
	defer timer.Stop()
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, domain.ErrBusy
	}
	defer func() { <-h.slots }()
	return argon2.IDKey(password, salt, passes, memory, threads, keyLen), nil
}

const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

func (h *Argon2Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	key, err := h.derive(ctx, []byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify returns an error only when the password could not be checked.
// An empty encoded hash means there is no account: it does the same work and fails.
func (h *Argon2Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	if encoded == "" {
		_, err := h.derive(ctx, []byte(password), make([]byte, argonSaltLen), argonTime, argonMemory, argonThreads, argonKeyLen)
		return false, err
	}
	var version int
	var memory, time uint32
	var threads uint8
	var rest string

	_, err := fmt.Sscanf(
		encoded,
		"argon2id$v=%d$m=%d,t=%d,p=%d$%s",
		&version, &memory, &time, &threads, &rest,
	)
	if err != nil {
		return false, nil
	}

	if version != argon2.Version {
		return false, nil
	}

	parts := strings.SplitN(rest, "$", 2)
	if len(parts) != 2 {
		return false, nil
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[0])
	if err != nil {
		return false, nil
	}

	expected, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false, nil
	}

	actual, err := h.derive(ctx, []byte(password), salt, time, memory, threads, uint32(len(expected)))
	if err != nil {
		return false, err
	}

	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

type RSAIssuer struct {
	privateKey *rsa.PrivateKey
	publicKey  rsa.PublicKey
	previous   []*rsa.PublicKey
	kid        string
	accessTTL  time.Duration
}

func NewRSAIssuer(privateKey *rsa.PrivateKey, accessTTL time.Duration) *RSAIssuer {
	return NewRSAIssuerWithPrevious(privateKey, nil, accessTTL)
}

func NewRSAIssuerWithPrevious(privateKey *rsa.PrivateKey, previous []*rsa.PublicKey, accessTTL time.Duration) *RSAIssuer {
	return &RSAIssuer{
		privateKey: privateKey,
		publicKey:  privateKey.PublicKey,
		previous:   previous,
		kid:        KidFor(&privateKey.PublicKey),
		accessTTL:  accessTTL,
	}
}

func KidFor(pub *rsa.PublicKey) string {
	e := big.NewInt(int64(pub.E)).Bytes()
	if len(e) == 0 {
		e = []byte{0}
	}

	h := sha256.New()
	h.Write(pub.N.Bytes())
	h.Write(e)

	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
}

func (i *RSAIssuer) Issue(ctx context.Context, claims domain.AccessTokenClaims) (string, time.Time, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(i.accessTTL)

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":      "mnglib.auth",
		"sub":      claims.Subject,
		"email":    claims.Email,
		"username": claims.Username,
		"iat":      now.Unix(),
		"exp":      expiresAt.Unix(),
	})
	token.Header["kid"] = i.kid

	signed, err := token.SignedString(i.privateKey)
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, expiresAt, nil
}

func (i *RSAIssuer) JWKSJSON() []byte {
	keys := []map[string]any{i.publicJWK(&i.publicKey)}
	for _, previous := range i.previous {
		if previous != nil && KidFor(previous) != i.kid {
			keys = append(keys, i.publicJWK(previous))
		}
	}
	jwks := map[string]any{
		"keys": keys,
	}

	data, err := json.Marshal(jwks)
	if err != nil {
		return []byte(`{"keys":[]}`)
	}

	return data
}

func (i *RSAIssuer) publicJWK(key *rsa.PublicKey) map[string]any {
	return map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": KidFor(key),
		"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}
}

func GeneratePrivateKey() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 2048)
}
