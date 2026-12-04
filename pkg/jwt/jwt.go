package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	RoleUser  = "USER"
	RoleAdmin = "ADMIN"

	issuer       = "traveloka-clone"
	minSecretLen = 32
)

// ErrOnvalidToken dikembalikan untuk token apa pun yang tidak bisa dipercaya:
// rusak, tanda tangan salah, kadaluwarsa, algoritma salah
var ErrInvalidToken = errors.New("invalid or expired token")

// Claims = isi token. RegisteredClaims sudah berisi sub, exp, iat, jti, iss.
type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Manager menyimpan secret + masa berlaku token
type Manager struct {
	secret    []byte
	accessTTL time.Duration
}

// Issue membuat access token untuk user. Mengembalikan token & waktu kadaluwarsanya
func (m *Manager) Issue(userID, role string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.accessTTL)

	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        uuid.NewString(), // jti: id unit per token
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return token, expiresAt, nil
}

// Parse memverifikasi tanda tangan, algoritma, issuer, dan exp
func (m *Manager) Parse(tokenString string) (*Claims, error) {
	claims := &Claims{}

	_, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, fmt.Errorf("%w : %v", ErrInvalidToken, err)
	}
	if claims.Subject == "" {
		return nil, fmt.Errorf("%w: subject kososng", ErrInvalidToken)
	}
	return claims, nil
}
