package identity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")
var ErrExists = errors.New("account already exists")

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}
type Account struct {
	User
	PasswordHash string
}
type Session struct {
	Hash    string
	CSRF    string
	User    *User
	Expires time.Time
}
type Store interface {
	FindAccount(context.Context, string) (Account, error)
	FindSession(context.Context, string) (Session, error)
	CreateSession(context.Context, Session) error
	Rotate(context.Context, string, Session, *Account) error
}
type PostgresStore struct{ Pool *pgxpool.Pool }

func (s PostgresStore) FindAccount(ctx context.Context, username string) (Account, error) {
	var account Account
	err := s.Pool.QueryRow(ctx, "SELECT id::text,username,password_hash FROM dev_account WHERE username=$1", username).Scan(&account.ID, &account.Username, &account.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, ErrNotFound
	}
	return account, err
}
func (s PostgresStore) FindSession(ctx context.Context, hash string) (Session, error) {
	var session Session
	var id, username string
	err := s.Pool.QueryRow(ctx, `SELECT s.token_hash,s.csrf_token,s.expires_at,COALESCE(a.id::text,''),COALESCE(a.username,'')
FROM dev_session s LEFT JOIN dev_account a ON a.id=s.account_id WHERE s.token_hash=$1 AND s.expires_at>now()`, hash).Scan(&session.Hash, &session.CSRF, &session.Expires, &id, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		return session, ErrNotFound
	}
	if id != "" {
		session.User = &User{ID: id, Username: username}
	}
	return session, err
}
func (s PostgresStore) CreateSession(ctx context.Context, session Session) error {
	var userID *string
	if session.User != nil {
		userID = &session.User.ID
	}
	_, err := s.Pool.Exec(ctx, "INSERT INTO dev_session(token_hash,csrf_token,account_id,expires_at) VALUES($1,$2,$3,$4)", session.Hash, session.CSRF, userID, session.Expires)
	return err
}

// Rotate replaces the anonymous/authenticated session in the same transaction as registration.
// Deleting the old session with RETURNING also prevents two concurrent uses from succeeding.
func (s PostgresStore) Rotate(ctx context.Context, previous string, next Session, account *Account) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var deleted string
	err = tx.QueryRow(ctx, "DELETE FROM dev_session WHERE token_hash=$1 AND expires_at>now() RETURNING token_hash", previous).Scan(&deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if account != nil {
		_, err = tx.Exec(ctx, "INSERT INTO dev_account(id,username,password_hash) VALUES($1,$2,$3)", account.ID, account.Username, account.PasswordHash)
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" {
			return ErrExists
		}
		if err != nil {
			return err
		}
	}
	var userID *string
	if next.User != nil {
		userID = &next.User.ID
	}
	_, err = tx.Exec(ctx, "INSERT INTO dev_session(token_hash,csrf_token,account_id,expires_at) VALUES($1,$2,$3,$4)", next.Hash, next.CSRF, userID, next.Expires)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
