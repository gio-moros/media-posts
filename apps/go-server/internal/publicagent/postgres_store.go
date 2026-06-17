package publicagent

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
)

type PostgresStore struct {
	db          *sql.DB
	idGenerator func() string
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{
		db:          db,
		idGenerator: newID,
	}
}

func (s *PostgresStore) CreatePopularPost(ctx context.Context, post PopularPost) (PopularPost, error) {
	const query = `INSERT INTO "PopularPosts" (id, category, topic, content, hook, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, NOW(), NOW()) RETURNING id, category, topic, content, hook`

	var created PopularPost
	err := s.db.QueryRowContext(ctx, query, s.idGenerator(), post.Category, post.Topic, post.Content, post.Hook).Scan(
		&created.ID,
		&created.Category,
		&created.Topic,
		&created.Content,
		&created.Hook,
	)
	if err != nil {
		return PopularPost{}, err
	}
	return created, nil
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate popular post id: %v", err))
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
