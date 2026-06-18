package integration

import (
	"context"
	"errors"
	"strings"

	redis "github.com/redis/go-redis/v9"
)

type RedisProviderPageStateStore struct {
	client *redis.Client
}

func NewRedisProviderPageStateStore(redisURL string) (*RedisProviderPageStateStore, error) {
	options, err := redis.ParseURL(strings.TrimSpace(redisURL))
	if err != nil {
		return nil, err
	}
	return &RedisProviderPageStateStore{client: redis.NewClient(options)}, nil
}

func (s *RedisProviderPageStateStore) OrganizationIDForState(ctx context.Context, state string) (string, error) {
	orgID, err := s.client.Get(ctx, "organization:"+strings.TrimSpace(state)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return orgID, err
}
