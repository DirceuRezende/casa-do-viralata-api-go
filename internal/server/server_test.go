package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/dirceurezende/casa-do-viralata-api/internal/animal"
	"github.com/dirceurezende/casa-do-viralata-api/internal/auth"
	"github.com/dirceurezende/casa-do-viralata-api/internal/config"
	"github.com/dirceurezende/casa-do-viralata-api/internal/postgres"
	"github.com/dirceurezende/casa-do-viralata-api/internal/server"
	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

const password = "secret12345"

var (
	db      *pgxpool.Pool
	handler http.Handler
	storage = &recordingStorage{}
	secret  = []byte("test-secret-0123456789abcdef0123456789")
)

// Um Postgres real (Testcontainers) para o pacote inteiro; cada teste começa com as tabelas vazias.
func TestMain(m *testing.M) {
	ctx := context.Background()
	ctr, err := tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.BasicWaitStrategies())
	if err != nil {
		fmt.Fprintln(os.Stderr, "testcontainers (Docker ligado?):", err)
		os.Exit(1)
	}
	code := func() int {
		defer testcontainers.TerminateContainer(ctr)
		url, err := ctr.ConnectionString(ctx, "sslmode=disable")
		if err == nil {
			err = postgres.Migrate(url)
		}
		if err == nil {
			db, err = postgres.Open(ctx, url)
		}
		if err == nil {
			cfg := config.Config{JWTSecret: secret, AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour}
			cfg.Storage.MaxFileSize = 5 * 1024 * 1024
			handler, err = server.New(db, cfg, storage)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer db.Close()
		return m.Run()
	}()
	os.Exit(code)
}

func reset(t *testing.T) {
	t.Helper()
	if _, err := db.Exec(context.Background(), `TRUNCATE users, user_roles, refresh_tokens, animals CASCADE`); err != nil {
		t.Fatal(err)
	}
	storage.clear()
}

// ---- helpers HTTP

type response struct {
	*httptest.ResponseRecorder
	t *testing.T
}

func call(t *testing.T, method, path, token, body string) response {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return response{rec, t}
}

func (r response) status(want int) response {
	r.t.Helper()
	if r.Code != want {
		r.t.Fatalf("status = %d, quer %d; corpo: %s", r.Code, want, r.Body)
	}
	return r
}

// json lê um campo do corpo por caminho simples ("items.0.slug").
func (r response) json(path string) any {
	r.t.Helper()
	var v any
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		r.t.Fatalf("corpo não é JSON: %s", r.Body)
	}
	for _, k := range strings.Split(path, ".") {
		switch node := v.(type) {
		case map[string]any:
			v = node[k]
		case []any:
			var i int
			fmt.Sscan(k, &i)
			v = node[i]
		}
	}
	return v
}

func (r response) eq(path string, want any) response {
	r.t.Helper()
	if got := r.json(path); fmt.Sprint(got) != fmt.Sprint(want) {
		r.t.Fatalf("%s = %v, quer %v; corpo: %s", path, got, want, r.Body)
	}
	return r
}

func (r response) length(path string, want int) response {
	r.t.Helper()
	got := r.json(path)
	if path == "" {
		json.Unmarshal(r.Body.Bytes(), &got)
	}
	if n := len(got.([]any)); n != want {
		r.t.Fatalf("len(%s) = %d, quer %d", path, n, want)
	}
	return r
}

// ---- helpers de usuário

type session struct{ id, access, refresh string }

func persistUser(t *testing.T, email string, admin bool) string {
	t.Helper()
	hash, _ := auth.Bcrypt{}.Hash(password)
	u, err := user.New(email, "Ana", hash, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if admin {
		u.Grant(user.RoleAdmin)
	}
	if err := user.NewStore(db).Save(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u.ID.String()
}

func login(t *testing.T, email, id string) session {
	t.Helper()
	r := call(t, "POST", "/api/auth/login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)).status(200)
	return session{id, r.json("accessToken").(string), r.json("refreshToken").(string)}
}

func newUser(t *testing.T, email string) session {
	return login(t, email, persistUser(t, email, false))
}
func newAdmin(t *testing.T, email string) session {
	return login(t, email, persistUser(t, email, true))
}

func refreshWith(t *testing.T, token string) response {
	return call(t, "POST", "/api/auth/refresh", "", fmt.Sprintf(`{"refreshToken":%q}`, token))
}

// ---- SecurityTest

func TestProtectedRoutesNeedAToken(t *testing.T) {
	reset(t)
	call(t, "GET", "/api/users", "", "").status(401)
	call(t, "POST", "/api/users", "", "").status(401)
	call(t, "GET", "/api/users/"+uuid.NewString(), "", "").status(401)
	call(t, "PUT", "/api/users/"+uuid.NewString(), "", "").status(401)
}

func TestTamperedAndExpiredTokensAreRejected(t *testing.T) {
	reset(t)
	ana := newUser(t, "ana@example.com")
	call(t, "GET", "/api/users/"+ana.id, ana.access[:len(ana.access)-2]+"xx", "").status(401)
	u := &user.User{ID: uuid.MustParse(ana.id), Roles: []user.Role{user.RoleAdmin}}
	expired, _, _ := auth.NewTokens(secret, time.Hour).Issue(u, time.Now().Add(-2*time.Hour))
	call(t, "GET", "/api/users/"+ana.id, expired, "").status(401)
}

func TestLoginRejectsWrongPasswordUnknownUserAndBlankBody(t *testing.T) {
	reset(t)
	newUser(t, "ana@example.com")
	call(t, "POST", "/api/auth/login", "", `{"email":"ana@example.com","password":"wrong-password"}`).status(401)
	call(t, "POST", "/api/auth/login", "", `{"email":"nobody@example.com","password":"secret12345"}`).status(401).
		eq("detail", "Credenciais inválidas")
	call(t, "POST", "/api/auth/login", "", `{"email":"","password":""}`).status(400)
}

func TestUserManagesOnlyThemselves(t *testing.T) {
	reset(t)
	ana, bob := newUser(t, "ana@example.com"), newUser(t, "bob@example.com")
	call(t, "GET", "/api/users/"+ana.id, ana.access, "").status(200)
	call(t, "PUT", "/api/users/"+ana.id, ana.access, `{"name":"Ana 2"}`).status(200).eq("name", "Ana 2")
	call(t, "GET", "/api/users/"+bob.id, ana.access, "").status(403)
	call(t, "PUT", "/api/users/"+bob.id, ana.access, `{"name":"x"}`).status(403)
}

func TestOnlyAdminCanList(t *testing.T) {
	reset(t)
	ana, admin := newUser(t, "ana@example.com"), newAdmin(t, "admin@example.com")
	call(t, "GET", "/api/users", ana.access, "").status(403)
	call(t, "GET", "/api/users", admin.access, "").status(200).eq("total", 2)
}

func TestAdminCanManageAnyUser(t *testing.T) {
	reset(t)
	ana, admin := newUser(t, "ana@example.com"), newAdmin(t, "admin@example.com")
	call(t, "GET", "/api/users/"+ana.id, admin.access, "").status(200)
	call(t, "PUT", "/api/users/"+ana.id, admin.access, `{"name":"Renomeada"}`).status(200)
}

func TestOpenAPIAndSwaggerArePublic(t *testing.T) {
	r := call(t, "GET", "/v3/api-docs", "", "").status(200)
	paths := r.json("paths").(map[string]any)
	if _, ok := paths["/api/users/{id}"]; !ok {
		t.Fatal("spec sem /api/users/{id}")
	}
	if _, ok := paths["/api/users"].(map[string]any)["post"]; ok {
		t.Fatal("spec com POST /api/users")
	}
	r.eq("components.securitySchemes.bearer.scheme", "bearer")
	call(t, "GET", "/swagger-ui/index.html", "", "").status(200)
}

func TestRefreshRotatesToken(t *testing.T) {
	reset(t)
	ana := newUser(t, "ana@example.com")
	if refreshWith(t, ana.refresh).status(200).json("accessToken") == "" {
		t.Fatal("accessToken vazio")
	}
	refreshWith(t, ana.refresh).status(401)
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	reset(t)
	ana := newUser(t, "ana@example.com")
	call(t, "POST", "/api/auth/logout", "", fmt.Sprintf(`{"refreshToken":%q}`, ana.refresh)).status(204)
	refreshWith(t, ana.refresh).status(401)
}

func TestInactiveUserCannotLoginOrRefresh(t *testing.T) {
	reset(t)
	ana := newUser(t, "ana@example.com")
	if _, err := db.Exec(context.Background(), `UPDATE users SET active = false WHERE id = $1`, ana.id); err != nil {
		t.Fatal(err)
	}
	refreshWith(t, ana.refresh).status(401)
	call(t, "POST", "/api/auth/login", "", `{"email":"ana@example.com","password":"secret12345"}`).status(401)
}

// ---- UserControllerTest (chamador ADMIN)

func TestGetUserFoundNotFoundAndMalformed(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin@example.com")
	id := persistUser(t, "get@example.com", false)
	call(t, "GET", "/api/users/"+id, admin.access, "").status(200).eq("id", id)
	call(t, "GET", "/api/users/"+uuid.NewString(), admin.access, "").status(404)
	call(t, "GET", "/api/users/not-a-uuid", admin.access, "").status(400)
}

func TestListUsersPaginationDefaultsAndValidation(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin@example.com")
	persistUser(t, "l1@example.com", false)
	persistUser(t, "l2@example.com", false)
	call(t, "GET", "/api/users?page=1&size=2", admin.access, "").status(200).
		length("items", 1).eq("page", 1).eq("size", 2).eq("total", 3)
	call(t, "GET", "/api/users", admin.access, "").status(200).eq("page", 0).eq("size", 20)
	for _, q := range []string{"page=-1", "size=0", "size=101", "page=abc"} {
		call(t, "GET", "/api/users?"+q, admin.access, "").status(400)
	}
}

func TestPutRenamesTrimmedNotFoundAndBlank(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin@example.com")
	id := persistUser(t, "put@example.com", false)
	call(t, "PUT", "/api/users/"+id, admin.access, `{"name":"  Bia "}`).status(200).eq("name", "Bia")
	call(t, "GET", "/api/users/"+id, admin.access, "").eq("name", "Bia")
	call(t, "PUT", "/api/users/"+uuid.NewString(), admin.access, `{"name":"Bia"}`).status(404)
	call(t, "PUT", "/api/users/"+id, admin.access, `{"name":" "}`).status(400)
}

func TestRemovedUserEndpointsAreRejected(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin@example.com")
	id := persistUser(t, "removed@example.com", false)
	call(t, "POST", "/api/users", admin.access, `{"name":"Ana"}`).status(405)
	call(t, "DELETE", "/api/users/"+id, admin.access, "").status(405)
	call(t, "POST", "/api/users/"+id+"/welcome", admin.access, "").status(404)
}

// ---- AnimalIntegrationTest

func TestAnonymousAndNonAdminCannotAccessBackoffice(t *testing.T) {
	reset(t)
	u := newUser(t, "user-animal@example.com")
	call(t, "GET", "/api/admin/animals", "", "").status(401)
	call(t, "POST", "/api/admin/animals/photos/presign", u.access, `{"contentType":"image/jpeg","contentLength":1024}`).status(403)
	call(t, "POST", "/api/admin/animals", u.access, `{}`).status(403)
}

func TestFullBackofficeAndPublicLifecycle(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin-animal@example.com")
	presign := func(ct string) string {
		return call(t, "POST", "/api/admin/animals/photos/presign", admin.access,
			fmt.Sprintf(`{"contentType":%q,"contentLength":2048}`, ct)).status(200).json("objectKey").(string)
	}
	create := func(body string) string {
		r := call(t, "POST", "/api/admin/animals", admin.access, body).status(201)
		if !strings.Contains(r.Header().Get("Location"), "/api/admin/animals/") {
			t.Fatalf("Location = %q", r.Header().Get("Location"))
		}
		return r.json("id").(string)
	}

	key1, key2 := presign("image/jpeg"), presign("image/png")
	pacocaID := create(fmt.Sprintf(`{"name":"Paçoca","species":"dog","size":"medium","ageGroup":"puppy","ageLabel":"6 meses",
		"sex":"male","weightKg":8.5,"neutered":true,"vaccinated":true,"dewormed":true,"goodWithKids":true,"goodWithPets":true,
		"temperament":["Brincalhão","Curioso"],"shortBio":"Filhotão orelhudo cheio de energia boa.",
		"story":"Encontrado próximo à estrada em Ferraz.","location":"Ferraz de Vasconcelos, SP","featured":true,
		"status":"available","photos":[{"objectKey":%q,"alt":"Paçoca foto 1"},{"objectKey":%q,"alt":"Paçoca foto 2"}],
		"rescuedAt":"2026-08-20"}`, key1, key2))
	key3 := presign("image/webp")
	thorID := create(fmt.Sprintf(`{"name":"Thor","species":"dog","size":"large","ageGroup":"adult","ageLabel":"3 anos",
		"sex":"male","weightKg":26.0,"neutered":false,"vaccinated":true,"dewormed":true,"goodWithKids":false,"goodWithPets":true,
		"temperament":["Atlético","Protetor gentil"],"shortBio":"Grandão manchado que ama caminhadas.",
		"story":"Chegou ao abrigo cheio de energia.","location":"Guarulhos, SP","featured":false,"status":"available",
		"photos":[{"objectKey":%q,"alt":"Thor foto 1"}],"rescuedAt":"2026-05-29"}`, key3))

	// busca sem acento no nome e no temperamento
	call(t, "GET", "/api/animals?q=pacoca", "", "").status(200).eq("total", 1).eq("items.0.slug", "pacoca").length("items.0.photos", 2)
	call(t, "GET", "/api/animals?q=atletico", "", "").status(200).eq("total", 1).eq("items.0.slug", "thor")
	call(t, "GET", "/api/animals?neutered=true&goodWithKids=true", "", "").status(200).eq("total", 1).eq("items.0.id", pacocaID)
	call(t, "GET", "/api/animals?page=0&pageSize=1", "", "").status(200).length("items", 1).eq("total", 2)
	call(t, "GET", "/api/animals/featured?limit=4", "", "").status(200).length("", 1).eq("0.slug", "pacoca")

	// update tirando key1: storage apaga key1 e o slug não muda
	call(t, "PUT", "/api/admin/animals/"+pacocaID, admin.access, fmt.Sprintf(`{"name":"Paçoca Feliz","species":"dog",
		"size":"medium","ageGroup":"puppy","ageLabel":"7 meses","sex":"male","weightKg":9.2,"neutered":true,"vaccinated":true,
		"dewormed":true,"goodWithKids":true,"goodWithPets":true,"temperament":["Brincalhão","Carinhoso"],
		"shortBio":"Filhotão orelhudo atualizado.","story":"História atualizada.","location":"Guarulhos, SP","featured":true,
		"status":"available","photos":[{"objectKey":%q,"alt":"Paçoca foto 2 capa"}],"rescuedAt":"2026-08-20"}`, key2)).
		status(200).eq("slug", "pacoca").length("photos", 1).eq("weightKg", 9.2).eq("rescuedAt", "2026-08-20")
	storage.expectDeleted(t, key1)

	// adotado sai da lista pública e do destaque, mas o slug ainda abre
	call(t, "PATCH", "/api/admin/animals/"+pacocaID+"/status", admin.access, `{"status":"adopted"}`).status(200).
		eq("status", "adopted").eq("featured", false)
	call(t, "PATCH", "/api/admin/animals/"+pacocaID+"/featured", admin.access, `{"featured":true}`).status(400)
	call(t, "GET", "/api/animals", "", "").status(200).eq("total", 1).eq("items.0.id", thorID)
	call(t, "GET", "/api/animals/pacoca", "", "").status(200).eq("status", "adopted")
	call(t, "GET", "/api/admin/animals", admin.access, "").status(200).eq("total", 2)
	call(t, "GET", "/api/admin/animals?status=adopted", admin.access, "").status(200).eq("total", 1)

	// delete apaga banco e as chaves restantes
	call(t, "DELETE", "/api/admin/animals/"+pacocaID, admin.access, "").status(204)
	storage.expectDeleted(t, key2)
	call(t, "GET", "/api/animals/pacoca", "", "").status(404)
	call(t, "DELETE", "/api/admin/animals/"+pacocaID, admin.access, "").status(404)
}

func TestAnimalValidationErrorsAreProblemDetails(t *testing.T) {
	reset(t)
	admin := newAdmin(t, "admin@example.com")
	r := call(t, "POST", "/api/admin/animals", admin.access, `{"name":"X"}`).status(400)
	if ct := r.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %s", ct)
	}
	call(t, "GET", "/api/animals?species=fish", "", "").status(400).eq("detail", "Espécie inválida: fish")
	call(t, "GET", "/api/animals?species=all", "", "").status(200)
	call(t, "GET", "/api/admin/animals/not-a-uuid", admin.access, "").status(400)
	call(t, "POST", "/api/admin/animals/photos/presign", admin.access, `{"contentType":"application/pdf","contentLength":10}`).status(400)
}

// ---- fake do storage (sem S3)

type recordingStorage struct {
	mu      sync.Mutex
	deleted []string
}

func (r *recordingStorage) PresignPut(_ context.Context, contentType string, _ int64) (animal.Upload, error) {
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}[contentType]
	key := "animals/" + uuid.NewString() + "." + ext
	return animal.Upload{UploadURL: "http://localhost:9000/presigned-upload/" + key, ObjectKey: key,
		PublicURL: r.PublicURL(key), ExpiresInSeconds: 600}, nil
}

func (r *recordingStorage) PublicURL(key string) string {
	return "http://localhost:9000/casa-do-viralata/" + key
}

func (r *recordingStorage) Delete(_ context.Context, keys []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleted = append(r.deleted, keys...)
}

func (r *recordingStorage) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleted = nil
}

func (r *recordingStorage) expectDeleted(t *testing.T, keys ...string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Equal(r.deleted, keys) {
		t.Fatalf("apagadas = %v, quer %v", r.deleted, keys)
	}
	r.deleted = nil
}
