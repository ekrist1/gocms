package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
)

// Token gives access to the API as a user. Laravel's own personal access tokens
// belong to the application's users, so GoCMS keeps these apart.
type Token struct {
	model.Model

	ID         int64      `json:"id"`
	UserID     string     `json:"user_id"`
	Name       string     `json:"name"`
	Token      string     `json:"-"` // a hash
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Token) TableName() string { return "cms_tokens" }

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// CreateToken returns a new token, and the text to send. Only a hash of the
// text is stored, so it can't be shown again.
func CreateToken(ctx context.Context, user *User, prefix, name string) (Token, string, error) {
	plain := prefix + str.Random(40)
	token := Token{UserID: user.ID, Name: name, Token: hashToken(plain)}
	return token, plain, model.Create(ctx, &token)
}

// UserByToken finds whose token it is, or returns nil.
func UserByToken(ctx context.Context, plain string) (*User, error) {
	if plain == "" {
		return nil, nil
	}
	ctx = db.Writer(ctx) // a replica can still have one that was deleted
	token, err := model.Query[Token]().WhereEq("token", hashToken(plain)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user, err := model.Find[User](ctx, token.UserID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if now := time.Now().UTC(); token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) >= time.Minute {
		if err := model.Update(ctx, &token, db.Values{"last_used_at": &now}); err != nil {
			return nil, err
		}
	}
	return &user, nil
}
