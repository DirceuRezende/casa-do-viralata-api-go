package user

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// Store persiste usuários no Postgres (tabelas users e user_roles).
type Store struct{ db *pgxpool.Pool }

func NewStore(db *pgxpool.Pool) *Store { return &Store{db: db} }

const selectUser = `SELECT id, email, name, password_hash, active, created_at,
	array(SELECT role FROM user_roles r WHERE r.user_id = u.id ORDER BY role) FROM users u `

// Save insere ou atualiza o usuário e seus papéis numa transação.
func (s *Store) Save(ctx context.Context, u *User) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, active, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET email = $2, name = $3, password_hash = $4, active = $5`,
			u.ID, u.Email, u.Name, u.PasswordHash, u.Active, u.CreatedAt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, u.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_roles (user_id, role) SELECT $1, unnest($2::text[])`, u.ID, u.RoleNames())
		return err
	})
}

func (s *Store) ByID(ctx context.Context, id uuid.UUID) (*User, error) {
	return scanUser(s.db.QueryRow(ctx, selectUser+`WHERE id = $1`, id))
}

func (s *Store) ByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(s.db.QueryRow(ctx, selectUser+`WHERE email = $1`, email))
}

// List devolve uma página ordenada por data de criação e o total de usuários.
func (s *Store) List(ctx context.Context, page, size int) ([]User, int, error) {
	var total int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(ctx, selectUser+`ORDER BY created_at, id LIMIT $1 OFFSET $2`, size, page*size)
	if err != nil {
		return nil, 0, err
	}
	users, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) {
		u, err := scanUser(r)
		if err != nil {
			return User{}, err
		}
		return *u, nil
	})
	return users, total, err
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	var roles []string
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Active, &u.CreatedAt, &roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		u.Roles = append(u.Roles, Role(r))
	}
	return &u, nil
}
