// Package animal cuida do catálogo de animais: regras do cadastro, busca pública, backoffice e fotos no S3.
package animal

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// Enums: o valor é o da API (minúsculo); no banco vão em maiúsculas, como o @Enumerated do JPA gravava.
type (
	Species  string
	Size     string
	AgeGroup string
	Sex      string
	Status   string
)

const (
	Dog       Species  = "dog"
	Cat       Species  = "cat"
	Small     Size     = "small"
	Medium    Size     = "medium"
	Large     Size     = "large"
	Puppy     AgeGroup = "puppy"
	Adult     AgeGroup = "adult"
	Senior    AgeGroup = "senior"
	Male      Sex      = "male"
	Female    Sex      = "female"
	Available Status   = "available"
	Reserved  Status   = "reserved"
	Adopted   Status   = "adopted"
)

// parseEnum normaliza e valida um valor da API. label é usado nas mensagens ("Espécie", "Porte"...).
func parseEnum[T ~string](raw, label, genderSuffix string, allowed ...T) (T, error) {
	v := T(strings.ToLower(strings.TrimSpace(raw)))
	if v == "" {
		return "", apperr.Invalid("%s é obrigatóri%s", label, genderSuffix)
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", apperr.Invalid("%s inválid%s: %s", label, genderSuffix, raw)
}

func ParseSpecies(s string) (Species, error) { return parseEnum(s, "Espécie", "a", Dog, Cat) }
func ParseSize(s string) (Size, error)       { return parseEnum(s, "Porte", "o", Small, Medium, Large) }
func ParseAgeGroup(s string) (AgeGroup, error) {
	return parseEnum(s, "Faixa etária", "a", Puppy, Adult, Senior)
}
func ParseSex(s string) (Sex, error) { return parseEnum(s, "Sexo", "o", Male, Female) }
func ParseStatus(s string) (Status, error) {
	return parseEnum(s, "Status", "o", Available, Reserved, Adopted)
}

// Date é uma data sem hora, serializada como "2006-01-02".
type Date struct{ time.Time }

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(d.Format(time.DateOnly))), nil
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	t, err := time.Parse(time.DateOnly, s)
	d.Time = t
	return err
}

type Photo struct {
	ID        uuid.UUID `json:"id"`
	ObjectKey *string   `json:"objectKey"`
	URL       string    `json:"url"`
	Alt       string    `json:"alt"`
}

// Animal é o agregado do catálogo; o JSON é o mesmo contrato da versão Java.
type Animal struct {
	ID           uuid.UUID `json:"id"`
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	Species      Species   `json:"species"`
	Size         Size      `json:"size"`
	AgeGroup     AgeGroup  `json:"ageGroup"`
	AgeLabel     string    `json:"ageLabel"`
	Sex          Sex       `json:"sex"`
	WeightKg     float64   `json:"weightKg"`
	Neutered     bool      `json:"neutered"`
	Vaccinated   bool      `json:"vaccinated"`
	Dewormed     bool      `json:"dewormed"`
	GoodWithKids bool      `json:"goodWithKids"`
	GoodWithPets bool      `json:"goodWithPets"`
	Temperament  []string  `json:"temperament"`
	ShortBio     string    `json:"shortBio"`
	Story        string    `json:"story"`
	Location     string    `json:"location"`
	Featured     bool      `json:"featured"`
	Status       Status    `json:"status"`
	Photos       []Photo   `json:"photos"`
	RescuedAt    Date      `json:"rescuedAt"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Input é o corpo de criação/edição. Ponteiros distinguem "ausente" de false/zero.
type Input struct {
	Name         string       `json:"name"`
	Species      string       `json:"species"`
	Size         string       `json:"size"`
	AgeGroup     string       `json:"ageGroup"`
	AgeLabel     string       `json:"ageLabel"`
	Sex          string       `json:"sex"`
	WeightKg     *float64     `json:"weightKg"`
	Neutered     *bool        `json:"neutered"`
	Vaccinated   *bool        `json:"vaccinated"`
	Dewormed     *bool        `json:"dewormed"`
	GoodWithKids *bool        `json:"goodWithKids"`
	GoodWithPets *bool        `json:"goodWithPets"`
	Temperament  []string     `json:"temperament"`
	ShortBio     string       `json:"shortBio"`
	Story        string       `json:"story"`
	Location     string       `json:"location"`
	Featured     *bool        `json:"featured"`
	Status       string       `json:"status"`
	Photos       []PhotoInput `json:"photos"`
	RescuedAt    *Date        `json:"rescuedAt"`
}

type PhotoInput struct {
	ObjectKey *string `json:"objectKey"`
	URL       *string `json:"url"`
	Alt       string  `json:"alt"`
}

const (
	maxTemperaments = 12
	maxPhotos       = 10
	maxWeightKg     = 150.0
)

// apply valida a entrada e só então altera o animal (em erro, nada muda).
func (a *Animal) apply(in Input, photos []Photo, now time.Time) (err error) {
	b := *a
	if b.Name, err = requireText(in.Name, "Nome", 120); err != nil {
		return err
	}
	if b.Species, err = ParseSpecies(in.Species); err != nil {
		return err
	}
	if b.Size, err = ParseSize(in.Size); err != nil {
		return err
	}
	if b.AgeGroup, err = ParseAgeGroup(in.AgeGroup); err != nil {
		return err
	}
	if b.AgeLabel, err = requireText(in.AgeLabel, "Idade", 60); err != nil {
		return err
	}
	if b.Sex, err = ParseSex(in.Sex); err != nil {
		return err
	}
	if in.WeightKg == nil || *in.WeightKg <= 0 {
		return apperr.Invalid("Peso aproximado deve ser maior que zero")
	}
	if *in.WeightKg > maxWeightKg {
		return apperr.Invalid("Peso aproximado deve ser no máximo 150.00 kg")
	}
	b.WeightKg = *in.WeightKg
	for _, f := range []struct {
		dst   *bool
		v     *bool
		field string
	}{
		{&b.Neutered, in.Neutered, "Castrado"},
		{&b.Vaccinated, in.Vaccinated, "Vacinado"},
		{&b.Dewormed, in.Dewormed, "Vermifugado"},
		{&b.GoodWithKids, in.GoodWithKids, "Convive com crianças"},
		{&b.GoodWithPets, in.GoodWithPets, "Convive com outros animais"},
		{&b.Featured, in.Featured, "Destaque"},
	} {
		if f.v == nil {
			return apperr.Invalid("%s é obrigatório", f.field)
		}
		*f.dst = *f.v
	}
	if b.Temperament, err = normalizeTemperament(in.Temperament); err != nil {
		return err
	}
	if b.ShortBio, err = requireText(in.ShortBio, "Resumo", 400); err != nil {
		return err
	}
	if b.Story, err = requireText(in.Story, "História", 5000); err != nil {
		return err
	}
	if b.Location, err = requireText(in.Location, "Localização", 120); err != nil {
		return err
	}
	if b.Status, err = ParseStatus(in.Status); err != nil {
		return err
	}
	if b.Status == Adopted {
		b.Featured = false
	}
	if len(photos) == 0 {
		return apperr.Invalid("Adicione ao menos uma foto do animal")
	}
	if len(photos) > maxPhotos {
		return apperr.Invalid("Máximo de %d fotos por animal", maxPhotos)
	}
	b.Photos = photos
	if in.RescuedAt == nil {
		return apperr.Invalid("Data de resgate é obrigatória")
	}
	b.RescuedAt = *in.RescuedAt
	b.UpdatedAt = now
	*a = b
	return nil
}

// ChangeStatus muda o status; adotado sai do destaque.
func (a *Animal) ChangeStatus(s Status, now time.Time) {
	a.Status = s
	if s == Adopted {
		a.Featured = false
	}
	a.UpdatedAt = now
}

func (a *Animal) SetFeatured(featured bool, now time.Time) error {
	if featured && a.Status == Adopted {
		return apperr.Invalid("Animal adotado não pode ficar em destaque")
	}
	a.Featured = featured
	a.UpdatedAt = now
	return nil
}

// objectKeys devolve as chaves no storage das fotos enviadas por upload.
func (a *Animal) objectKeys() []string {
	var keys []string
	for _, p := range a.Photos {
		if p.ObjectKey != nil {
			keys = append(keys, *p.ObjectKey)
		}
	}
	return keys
}

func requireText(raw, field string, max int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", apperr.Invalid("%s é obrigatório", field)
	}
	if utf8.RuneCountInString(v) > max {
		return "", apperr.Invalid("%s excede %d caracteres", field, max)
	}
	return v, nil
}

// normalizeTemperament limpa os traços e remove repetidos ignorando maiúsculas.
func normalizeTemperament(raw []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, t := range raw {
		clean, err := requireText(t, "Temperamento", 80)
		if err != nil {
			return nil, err
		}
		if key := strings.ToLower(clean); !seen[key] {
			seen[key] = true
			out = append(out, clean)
		}
	}
	switch {
	case len(out) == 0:
		return nil, apperr.Invalid("Informe ao menos um traço de temperamento")
	case len(out) > maxTemperaments:
		return nil, apperr.Invalid("Máximo de %d traços de temperamento", maxTemperaments)
	}
	return out, nil
}

// foldAccents remove acentos e passa para minúsculas ("Paçoca" -> "pacoca").
func foldAccents(s string) string {
	out, _, _ := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn))), s)
	return strings.ToLower(out)
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// slugFromName gera "pacoca-mel" a partir de "Paçoca & Mel!"; sem nada aproveitável, "animal".
func slugFromName(name string) string {
	slug := strings.Trim(nonAlnum.ReplaceAllString(foldAccents(name), "-"), "-")
	if len(slug) > 120 {
		slug = strings.Trim(slug[:120], "-")
	}
	if slug == "" {
		return "animal"
	}
	return slug
}
