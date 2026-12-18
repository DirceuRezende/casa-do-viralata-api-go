package animal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// Filter: campos vazios/nil não filtram.
type Filter struct {
	Species      Species
	Size         Size
	AgeGroup     AgeGroup
	Sex          Sex
	Status       Status
	Neutered     *bool
	Vaccinated   *bool
	Dewormed     *bool
	GoodWithKids *bool
	GoodWithPets *bool
	Featured     *bool
	Query        string
}

// Store persiste animais no Postgres (animals, animal_temperaments, animal_photos).
type Store struct{ db *pgxpool.Pool }

func NewStore(db *pgxpool.Pool) *Store { return &Store{db: db} }

// Temperamentos e fotos vêm no mesmo SELECT (array e json_agg), sem N+1.
const selectAnimal = `SELECT id, slug, name, lower(species), lower(size), lower(age_group), age_label, lower(sex),
	weight_kg::float8, neutered, vaccinated, dewormed, good_with_kids, good_with_pets,
	array(SELECT trait FROM animal_temperaments t WHERE t.animal_id = a.id ORDER BY position),
	short_bio, story, location, featured, lower(status),
	coalesce((SELECT json_agg(json_build_object('id', p.id, 'objectKey', p.object_key, 'url', p.url, 'alt', p.alt)
		ORDER BY p.position) FROM animal_photos p WHERE p.animal_id = a.id), '[]'),
	rescued_at, created_at, updated_at
	FROM animals a `

const defaultOrder = ` ORDER BY featured DESC, rescued_at DESC, created_at DESC, id`

func scanAnimal(row pgx.Row) (*Animal, error) {
	var a Animal
	var rescued time.Time
	err := row.Scan(&a.ID, &a.Slug, &a.Name, &a.Species, &a.Size, &a.AgeGroup, &a.AgeLabel, &a.Sex,
		&a.WeightKg, &a.Neutered, &a.Vaccinated, &a.Dewormed, &a.GoodWithKids, &a.GoodWithPets,
		&a.Temperament, &a.ShortBio, &a.Story, &a.Location, &a.Featured, &a.Status,
		&a.Photos, &rescued, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.RescuedAt = Date{rescued}
	return &a, nil
}

func (s *Store) ByID(ctx context.Context, id uuid.UUID) (*Animal, error) {
	return scanAnimal(s.db.QueryRow(ctx, selectAnimal+`WHERE id = $1`, id))
}

func (s *Store) BySlug(ctx context.Context, slug string) (*Animal, error) {
	return scanAnimal(s.db.QueryRow(ctx, selectAnimal+`WHERE slug = $1`, slug))
}

func (s *Store) SlugExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM animals WHERE slug = $1)`, slug).Scan(&exists)
	return exists, err
}

func (s *Store) Count(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM animals`).Scan(&n)
	return n, err
}

// List devolve a página pedida e o total de animais que casam com o filtro.
func (s *Store) List(ctx context.Context, f Filter, page, size int) ([]Animal, int, error) {
	where, args := f.sql()
	var total int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM animals a`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, page*size)
	rows, err := s.db.Query(ctx, selectAnimal+where+defaultOrder+
		fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	animals, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Animal, error) {
		a, err := scanAnimal(r)
		if err != nil {
			return Animal{}, err
		}
		return *a, nil
	})
	return animals, total, err
}

// sql monta o WHERE com parâmetros posicionais. A busca textual ignora acentos e maiúsculas.
func (f Filter) sql() (string, []any) {
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	// Ordem fixa: o mesmo filtro gera sempre o mesmo SQL (bom para o cache de prepared statements).
	for _, e := range []struct{ col, v string }{
		{"species", string(f.Species)}, {"size", string(f.Size)}, {"age_group", string(f.AgeGroup)},
		{"sex", string(f.Sex)}, {"status", string(f.Status)},
	} {
		if e.v != "" {
			add(e.col+" = $%d", strings.ToUpper(e.v))
		}
	}
	for _, e := range []struct {
		col string
		v   *bool
	}{
		{"neutered", f.Neutered}, {"vaccinated", f.Vaccinated}, {"dewormed", f.Dewormed},
		{"good_with_kids", f.GoodWithKids}, {"good_with_pets", f.GoodWithPets}, {"featured", f.Featured},
	} {
		if e.v != nil {
			add(e.col+" = $%d", *e.v)
		}
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(foldAccents(q))
		add(`(unaccent(lower(a.name)) LIKE $%[1]d ESCAPE '\'
			OR unaccent(lower(a.short_bio)) LIKE $%[1]d ESCAPE '\'
			OR unaccent(lower(a.location)) LIKE $%[1]d ESCAPE '\'
			OR EXISTS (SELECT 1 FROM animal_temperaments t
				WHERE t.animal_id = a.id AND unaccent(lower(t.trait)) LIKE $%[1]d ESCAPE '\'))`, "%"+like+"%")
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// Save insere ou atualiza o animal e substitui temperamentos e fotos, tudo numa transação.
func (s *Store) Save(ctx context.Context, a *Animal) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO animals (id, slug, name, species, size, age_group, age_label, sex,
			weight_kg, neutered, vaccinated, dewormed, good_with_kids, good_with_pets, short_bio, story, location,
			featured, status, rescued_at, created_at, updated_at)
			VALUES ($1, $2, $3, upper($4), upper($5), upper($6), $7, upper($8), $9, $10, $11, $12, $13, $14,
				$15, $16, $17, $18, upper($19), $20, $21, $22)
			ON CONFLICT (id) DO UPDATE SET name = $3, species = upper($4), size = upper($5), age_group = upper($6),
				age_label = $7, sex = upper($8), weight_kg = $9, neutered = $10, vaccinated = $11, dewormed = $12,
				good_with_kids = $13, good_with_pets = $14, short_bio = $15, story = $16, location = $17,
				featured = $18, status = upper($19), rescued_at = $20, updated_at = $22`,
			a.ID, a.Slug, a.Name, string(a.Species), string(a.Size), string(a.AgeGroup), a.AgeLabel, string(a.Sex),
			a.WeightKg, a.Neutered, a.Vaccinated, a.Dewormed, a.GoodWithKids, a.GoodWithPets,
			a.ShortBio, a.Story, a.Location, a.Featured, string(a.Status), a.RescuedAt.Time, a.CreatedAt, a.UpdatedAt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM animal_temperaments WHERE animal_id = $1`, a.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO animal_temperaments (animal_id, position, trait)
			SELECT $1, ord - 1, trait FROM unnest($2::text[]) WITH ORDINALITY AS t(trait, ord)`,
			a.ID, a.Temperament); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM animal_photos WHERE animal_id = $1`, a.ID); err != nil {
			return err
		}
		for i, p := range a.Photos {
			if _, err := tx.Exec(ctx, `INSERT INTO animal_photos (id, animal_id, object_key, url, alt, position)
				VALUES ($1, $2, $3, $4, $5, $6)`, p.ID, a.ID, p.ObjectKey, p.URL, p.Alt, i); err != nil {
				return err
			}
		}
		return nil
	})
}

// Delete apaga o animal (fotos e temperamentos caem por cascade). Inexistente devolve apperr.ErrNotFound.
func (s *Store) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM animals WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = apperr.ErrNotFound
	}
	return err
}
