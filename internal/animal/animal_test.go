package animal

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func isInvalid(err error) bool {
	var v *apperr.ValidationError
	return errors.As(err, &v)
}

var validPhotos = []Photo{{URL: "/images/pets/pipoca.jpg", Alt: "Foto da Pipoca"}}

// sampleInput devolve uma entrada válida; os testes alteram só o campo que interessa.
func sampleInput() Input {
	return Input{
		Name: "Thor", Species: "dog", Size: "large", AgeGroup: "adult", AgeLabel: "3 anos", Sex: "male",
		WeightKg: new(26.0), Neutered: new(true), Vaccinated: new(true), Dewormed: new(true),
		GoodWithKids: new(true), GoodWithPets: new(true),
		Temperament: []string{"Atlético", "Protetor gentil"},
		ShortBio:    "Grandão manchado.", Story: "História completa.", Location: "Guarulhos, SP",
		Featured: new(true), Status: "available",
		Photos:    []PhotoInput{{URL: new("/images/pets/thor.jpg"), Alt: "Thor"}},
		RescuedAt: &Date{time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC)},
	}
}

func TestSlugFromNameNormalizesAccentsAndPunctuation(t *testing.T) {
	for name, want := range map[string]string{"Paçoca & Mel!": "pacoca-mel", "Tangerina": "tangerina", "!!!": "animal"} {
		if got := slugFromName(name); got != want {
			t.Errorf("slugFromName(%q) = %q, quer %q", name, got, want)
		}
	}
}

func TestApplyNormalizesAndClearsFeaturedWhenAdopted(t *testing.T) {
	in := sampleInput()
	in.Name = "  Thor "
	in.Temperament = []string{"Atlético", "atletico", "  Brincalhão "}
	in.Status = "adopted"
	var a Animal
	if err := a.apply(in, validPhotos, now); err != nil {
		t.Fatal(err)
	}
	if a.Name != "Thor" || a.Featured {
		t.Fatalf("name=%q featured=%v", a.Name, a.Featured)
	}
	if !slices.Equal(a.Temperament, []string{"Atlético", "atletico", "Brincalhão"}) {
		t.Fatalf("temperament = %v", a.Temperament)
	}
}

func TestDeduplicatesCaseInsensitiveTemperaments(t *testing.T) {
	in := sampleInput()
	in.Temperament = []string{"Calmo", "CALMO", "Docil"}
	var a Animal
	if err := a.apply(in, validPhotos, now); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Temperament, []string{"Calmo", "Docil"}) {
		t.Fatalf("temperament = %v", a.Temperament)
	}
}

func TestRejectsInvalidWeightPhotosAndFeaturedOnAdopted(t *testing.T) {
	zero := sampleInput()
	zero.WeightKg = new(0.0)
	var a Animal
	if err := a.apply(zero, validPhotos, now); !isInvalid(err) {
		t.Errorf("peso zero: %v", err)
	}
	if err := a.apply(sampleInput(), nil, now); !isInvalid(err) {
		t.Errorf("sem fotos: %v", err)
	}
	missing := sampleInput()
	missing.Neutered = nil
	if err := a.apply(missing, validPhotos, now); !isInvalid(err) {
		t.Errorf("booleano ausente: %v", err)
	}

	if err := a.apply(sampleInput(), validPhotos, now); err != nil {
		t.Fatal(err)
	}
	a.ChangeStatus(Adopted, now.Add(time.Minute))
	if a.Featured {
		t.Fatal("adotado continuou em destaque")
	}
	if err := a.SetFeatured(true, now.Add(2*time.Minute)); !isInvalid(err) {
		t.Fatalf("destaque em adotado: %v", err)
	}
}

func TestApplyLeavesAnimalUntouchedOnError(t *testing.T) {
	var a Animal
	a.apply(sampleInput(), validPhotos, now)
	bad := sampleInput()
	bad.Name = "Outro"
	bad.Status = "sumido"
	if err := a.apply(bad, validPhotos, now); !isInvalid(err) || a.Name != "Thor" {
		t.Fatalf("err=%v name=%q", err, a.Name)
	}
}
