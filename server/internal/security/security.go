package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/argon2"
)

func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return fmt.Sprintf("argon2id$3$65536$2$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "argon2id" {
		return false
	}
	tVal, err1 := strconv.ParseUint(parts[1], 10, 32)
	mVal, err2 := strconv.ParseUint(parts[2], 10, 32)
	pVal, err3 := strconv.ParseUint(parts[3], 10, 8)
	salt, err4 := base64.RawStdEncoding.DecodeString(parts[4])
	expected, err5 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
		return false
	}
	computed := argon2.IDKey([]byte(password), salt, uint32(tVal), uint32(mVal), uint8(pVal), uint32(len(expected)))
	return subtle.ConstantTimeCompare(computed, expected) == 1
}

type Claims struct {
	UserID string `json:"uid"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Name   string `json:"name"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(secret string, accessMin, refreshDays int) *TokenManager {
	return &TokenManager{
		secret:     []byte(secret),
		accessTTL:  time.Duration(accessMin) * time.Minute,
		refreshTTL: time.Duration(refreshDays) * 24 * time.Hour,
	}
}

func (tm *TokenManager) RefreshTTL() time.Duration { return tm.refreshTTL }

func (tm *TokenManager) IssueAccessToken(userID, email, role, name string) (string, time.Time, error) {
	exp := time.Now().UTC().Add(tm.accessTTL)
	claims := Claims{
		UserID: userID,
		Email:  email,
		Role:   role,
		Name:   name,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "tsl-telephony",
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(tm.secret)
	return signed, exp, err
}

func (tm *TokenManager) ParseAccessToken(tokenStr string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return tm.secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, errors.New("invalid or expired token")
	}
	c, ok := parsed.Claims.(*Claims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return c, nil
}

type SecretBox struct {
	key []byte
}

func NewSecretBox(hexKey string) (*SecretBox, error) {
	k, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(k) != 32 {
		return nil, errors.New("encryption key must be 32-byte hex")
	}
	return &SecretBox{key: k}, nil
}

func (b *SecretBox) Encrypt(plain string) (string, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func (b *SecretBox) Decrypt(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	return string(plain), err
}

func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func SHA256Hex(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func ComputeHMAC(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func GenerateOTP(length int) (string, error) {
	if length < 4 || length > 8 {
		length = 6
	}
	var sb strings.Builder
	ten := big.NewInt(10)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		sb.WriteByte(byte('0' + n.Int64()))
	}
	return sb.String(), nil
}

func GenerateGatewayEnrollCode() string {
	const alpha = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	chunk := func(n int) string {
		var sb strings.Builder
		max := big.NewInt(int64(len(alpha)))
		for i := 0; i < n; i++ {
			v, _ := rand.Int(rand.Reader, max)
			sb.WriteByte(alpha[v.Int64()])
		}
		return sb.String()
	}
	return fmt.Sprintf("TEL-%s-%s-%s", chunk(4), chunk(4), chunk(4))
}

func GenerateAPIKey() (rawKey, prefix, hash string) {
	secret := RandomHex(24)
	rawKey = "tsl_tel_live_" + secret
	prefix = rawKey[:20]
	hash = SHA256Hex([]byte(rawKey))
	return
}

func ComputeGatewaySignature(secret, method, reqPath, ts, nonce string, body []byte) string {
	bodyHash := SHA256Hex(body)
	payload := strings.Join([]string{strings.ToUpper(method), reqPath, ts, nonce, bodyHash}, "\n")
	return ComputeHMAC(secret, []byte(payload))
}

type NonceCache struct {
	mu   sync.Mutex
	seen map[string]time.Time
	ttl  time.Duration
}

func NewNonceCache(ttl time.Duration) *NonceCache {
	return &NonceCache{seen: make(map[string]time.Time), ttl: ttl}
}

func (nc *NonceCache) VerifyGatewayRequest(secret, gwID, method, reqPath, ts, nonce, sig string, body []byte) error {
	if gwID == "" || ts == "" || nonce == "" || sig == "" {
		return errors.New("missing gateway authentication headers")
	}
	tsInt, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errors.New("invalid timestamp")
	}
	diff := time.Since(time.Unix(tsInt, 0))
	if diff < -5*time.Minute || diff > 5*time.Minute {
		return errors.New("timestamp skew exceeded")
	}
	expected := ComputeGatewaySignature(secret, method, reqPath, ts, nonce, body)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(sig)), []byte(expected)) != 1 {
		return errors.New("invalid HMAC signature")
	}
	nc.mu.Lock()
	defer nc.mu.Unlock()
	now := time.Now()
	if len(nc.seen) > 4096 {
		for k, exp := range nc.seen {
			if now.After(exp) {
				delete(nc.seen, k)
			}
		}
	}
	key := gwID + ":" + nonce
	if exp, exists := nc.seen[key]; exists && now.Before(exp) {
		return errors.New("replayed nonce")
	}
	nc.seen[key] = now.Add(nc.ttl)
	return nil
}

// RateLimiter supports configurable per-key sliding 1-minute windows.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	defRPM  int
}

func NewRateLimiter(defaultRPM int) *RateLimiter {
	return &RateLimiter{buckets: make(map[string][]time.Time), defRPM: defaultRPM}
}

func (rl *RateLimiter) Allow(key string) bool {
	return rl.AllowWithLimit(key, rl.defRPM)
}

func (rl *RateLimiter) AllowWithLimit(key string, limit int) bool {
	if limit <= 0 {
		limit = rl.defRPM
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-1 * time.Minute)
	arr := rl.buckets[key]
	kept := arr[:0]
	for _, t := range arr {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		rl.buckets[key] = kept
		return false
	}
	kept = append(kept, now)
	rl.buckets[key] = kept
	return true
}
