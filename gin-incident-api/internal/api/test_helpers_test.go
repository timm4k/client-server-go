package api

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"gin-incident-api/internal/config"
	"gin-incident-api/internal/database"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

type testAPI struct {
	router *gin.Engine
	db     *gorm.DB
	secret string
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	if testing.Short() {
		t.Skip("PostgreSQL integration test")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("Could not read the local .env file")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		t.Fatal("Open PostgreSQL administrator connection")
	}
	t.Cleanup(func() {
		if err := admin.Close(); err != nil {
			t.Error(err)
		}
	})
	random := make([]byte, 12)
	if _, err = rand.Read(random); err != nil {
		t.Fatal(err)
	}
	dbName := "test_incidents_" + hex.EncodeToString(random)
	if _, err = admin.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, dbName)); err != nil {
		t.Fatalf("Create isolated test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(fmt.Sprintf(`DROP DATABASE "%s"`, dbName)); err != nil {
			t.Error(err)
		}
	})
	dsn, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + dbName
	db, err := database.Open(dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	gin.SetMode(gin.TestMode)
	router, err := NewRouter(db, cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		t.Fatal(err)
	}
	return &testAPI{router: router, db: db, secret: cfg.JWTSecret}
}

func (a *testAPI) request(t *testing.T, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	a.router.ServeHTTP(recorder, req)
	return recorder
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func expectStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("Got HTTP %d, want %d: %s", response.Code, want, response.Body.String())
	}
}

func (a *testAPI) loginEngineer(t *testing.T) string {
	t.Helper()
	credentials := map[string]string{"email": "engineer@example.com", "password": "test-password-123"}
	expectStatus(t, a.request(t, "POST", "/api/v1/auth/register", credentials, ""), 201)
	response := a.request(t, "POST", "/api/v1/auth/login", credentials, "")
	expectStatus(t, response, 200)
	return decode[TokenResponse](t, response).Token
}
