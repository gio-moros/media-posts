package account

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"

	redis "github.com/redis/go-redis/v9"
)

const (
	walletChallengeTTL     = time.Minute
	walletChallengeKeyBase = "wallet:"
	base58Alphabet         = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
)

type WalletChallengeStore interface {
	SetWalletChallenge(ctx context.Context, publicKey string, challenge string, ttl time.Duration) error
	WalletChallenge(ctx context.Context, publicKey string) (string, error)
}

type inMemoryWalletChallengeStore struct {
	mu     sync.Mutex
	values map[string]walletChallengeEntry
}

type walletChallengeEntry struct {
	challenge string
	expiresAt time.Time
}

func NewInMemoryWalletChallengeStore() WalletChallengeStore {
	return &inMemoryWalletChallengeStore{
		values: map[string]walletChallengeEntry{},
	}
}

func (s *inMemoryWalletChallengeStore) SetWalletChallenge(_ context.Context, publicKey string, challenge string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.values[walletChallengeKey(publicKey)] = walletChallengeEntry{
		challenge: challenge,
		expiresAt: time.Now().Add(ttl),
	}
	return nil
}

func (s *inMemoryWalletChallengeStore) WalletChallenge(_ context.Context, publicKey string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := walletChallengeKey(publicKey)
	entry, ok := s.values[key]
	if !ok {
		return "", nil
	}
	if !entry.expiresAt.IsZero() && time.Now().After(entry.expiresAt) {
		delete(s.values, key)
		return "", nil
	}
	return entry.challenge, nil
}

type redisWalletChallengeStore struct {
	client *redis.Client
}

func NewRedisWalletChallengeStore(redisURL string) (WalletChallengeStore, error) {
	options, err := redis.ParseURL(strings.TrimSpace(redisURL))
	if err != nil {
		return nil, err
	}
	return &redisWalletChallengeStore{client: redis.NewClient(options)}, nil
}

func (s *redisWalletChallengeStore) SetWalletChallenge(ctx context.Context, publicKey string, challenge string, ttl time.Duration) error {
	return s.client.Set(ctx, walletChallengeKey(publicKey), challenge, ttl).Err()
}

func (s *redisWalletChallengeStore) WalletChallenge(ctx context.Context, publicKey string) (string, error) {
	challenge, err := s.client.Get(ctx, walletChallengeKey(publicKey)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return challenge, err
}

type walletProviderToken struct {
	PublicKey string `json:"publicKey"`
	Challenge string `json:"challenge"`
	Signature string `json:"signature"`
}

func (s *Service) CreateWalletChallenge(ctx context.Context, publicKey string) (string, error) {
	publicKey = strings.TrimSpace(publicKey)
	if publicKey == "" {
		return "", nil
	}

	challenge := make([]byte, 32)
	if _, err := rand.Read(challenge); err != nil {
		return "", err
	}
	encoded := hex.EncodeToString(challenge)
	if err := s.cfg.WalletChallengeStore.SetWalletChallenge(ctx, publicKey, encoded, walletChallengeTTL); err != nil {
		return "", err
	}
	return encoded, nil
}

func (s *Service) walletOAuthToken(ctx context.Context, code string) (string, error) {
	token, err := parseWalletProviderToken(code)
	if err != nil {
		return "", err
	}

	expected, err := s.cfg.WalletChallengeStore.WalletChallenge(ctx, token.PublicKey)
	if err != nil {
		return "", err
	}
	if expected == "" || expected != token.Challenge {
		return "", ErrInvalidProviderToken
	}

	if !verifyWalletSignature(token) {
		return "", ErrInvalidProviderToken
	}
	return strings.TrimSpace(code), nil
}

func (s *Service) walletOAuthUser(ctx context.Context, token string) (ProviderUser, error) {
	providerToken, err := s.walletOAuthToken(ctx, token)
	if err != nil {
		return ProviderUser{}, err
	}
	parsed, err := parseWalletProviderToken(providerToken)
	if err != nil {
		return ProviderUser{}, err
	}

	walletID := "wallet_" + parsed.PublicKey
	return ProviderUser{ID: walletID, Email: walletID}, nil
}

func parseWalletProviderToken(code string) (walletProviderToken, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return walletProviderToken{}, ErrInvalidProviderToken
	}

	raw, err := base64Decode(code)
	if err != nil {
		return walletProviderToken{}, ErrInvalidProviderToken
	}

	var token walletProviderToken
	if err := json.Unmarshal(raw, &token); err != nil {
		return walletProviderToken{}, ErrInvalidProviderToken
	}
	token.PublicKey = strings.TrimSpace(token.PublicKey)
	token.Challenge = strings.TrimSpace(token.Challenge)
	token.Signature = strings.TrimSpace(token.Signature)
	if token.PublicKey == "" || token.Challenge == "" || token.Signature == "" {
		return walletProviderToken{}, ErrInvalidProviderToken
	}
	return token, nil
}

func verifyWalletSignature(token walletProviderToken) bool {
	publicKey, err := decodeBase58(token.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return false
	}

	signatureHex := strings.TrimPrefix(strings.TrimPrefix(token.Signature, "0x"), "0X")
	signature, err := hex.DecodeString(signatureHex)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return false
	}

	return ed25519.Verify(ed25519.PublicKey(publicKey), []byte(token.Challenge), signature)
}

func decodeBase58(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, ErrInvalidProviderToken
	}

	result := big.NewInt(0)
	radix := big.NewInt(58)
	for _, character := range value {
		index := strings.IndexRune(base58Alphabet, character)
		if index < 0 {
			return nil, ErrInvalidProviderToken
		}
		result.Mul(result, radix)
		result.Add(result, big.NewInt(int64(index)))
	}

	decoded := result.Bytes()
	for _, character := range value {
		if character != '1' {
			break
		}
		decoded = append([]byte{0}, decoded...)
	}
	return decoded, nil
}

func walletChallengeKey(publicKey string) string {
	return walletChallengeKeyBase + strings.TrimSpace(publicKey)
}
