package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gin-incident-api/internal/auth"
	"gin-incident-api/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func validIncident() map[string]string {
	return map[string]string{"title": "Gateway overheating", "description": "Core temperature reached 85C", "priority": "critical"}
}

func TestIncidentLifecycle(t *testing.T) {
	a := newTestAPI(t)
	list := a.request(t, "GET", "/api/v1/incidents", nil, "")
	expectStatus(t, list, 200)
	if strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatal("Empty list must be []")
	}
	token := a.loginEngineer(t)
	created := a.request(t, "POST", "/api/v1/incidents", validIncident(), token)
	expectStatus(t, created, 201)
	incident := decode[model.Incident](t, created)
	claims, err := auth.Parse(a.secret, token)
	if err != nil {
		t.Fatal(err)
	}
	if incident.ID == 0 || incident.UserID != claims.UserID || incident.Status != "open" || incident.CreatedAt.IsZero() {
		t.Fatal("Incident did not retain authenticated identity, default status or creation date")
	}
	path := fmt.Sprintf("/api/v1/incidents/%d", incident.ID)
	if created.Header().Get("Location") != path {
		t.Fatal("Missing incident Location")
	}
	expectStatus(t, a.request(t, "GET", path, nil, ""), 200)
	for _, status := range []string{"in_progress", "resolved", "closed", "open"} {
		response := a.request(t, "PATCH", path+"/status", map[string]string{"status": status}, token)
		expectStatus(t, response, 200)
		if decode[model.Incident](t, response).Status != status {
			t.Fatalf("Status %s was not returned", status)
		}
	}
	pool, err := a.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err = pool.Ping(); err != nil {
		t.Fatal(err)
	}
	var stored model.Incident
	if err = a.db.First(&stored, incident.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Title != incident.Title {
		t.Fatal("Incident was not persisted")
	}
	deleted := a.request(t, "DELETE", path, nil, token)
	expectStatus(t, deleted, 204)
	if deleted.Body.Len() != 0 {
		t.Fatal("DELETE must return an empty body")
	}
	expectStatus(t, a.request(t, "GET", path, nil, ""), 404)
	expectStatus(t, a.request(t, "DELETE", path, nil, token), 404)
	expectStatus(t, a.request(t, "PATCH", path+"/status", map[string]string{"status": "open"}, token), 404)
}

func TestIncidentValidation(t *testing.T) {
	a := newTestAPI(t)
	token := a.loginEngineer(t)
	for name, fieldValue := range map[string][2]string{
		"invalid priority": {"priority", "urgent"}, "short title": {"title", "ab"}, "long title": {"title", strings.Repeat("x", 101)},
		"blank title": {"title", "   "}, "blank description": {"description", "  "}, "missing description": {"description", ""},
		"short normalized title": {"title", " a "},
	} {
		t.Run(name, func(t *testing.T) {
			body := validIncident()
			body[fieldValue[0]] = fieldValue[1]
			response := a.request(t, "POST", "/api/v1/incidents", body, token)
			expectStatus(t, response, 400)
			if len(decode[ErrorResponse](t, response).Fields) == 0 {
				t.Fatal("Expected detailed validation errors")
			}
		})
	}
	for _, body := range []any{map[string]any{"title": 42}, map[string]any{"user_id": 999}, nil, []string{"unexpected"}} {
		expectStatus(t, a.request(t, "POST", "/api/v1/incidents", body, token), 400)
	}
	for _, id := range []string{"0", "-1", "abc", "1 OR 1=1", "01"} {
		expectStatus(t, a.request(t, "GET", "/api/v1/incidents/"+strings.ReplaceAll(id, " ", "%20"), nil, ""), 400)
	}
	expectStatus(t, a.request(t, "GET", "/api/v1/incidents/999999", nil, ""), 404)
	var count int64
	if err := a.db.Model(&model.Incident{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("Invalid input created incidents")
	}
}

func TestProtectedRoutes(t *testing.T) {
	a := newTestAPI(t)
	token := a.loginEngineer(t)
	expired, err := auth.Issue(a.secret, 1, -time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := auth.Issue("another-private-signing-key-32-bytes", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"user_id": 1}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "invalid", expired, wrong, unsigned} {
		for _, operation := range []struct {
			method, path string
			body         any
		}{
			{"POST", "/api/v1/incidents", validIncident()}, {"PATCH", "/api/v1/incidents/1/status", map[string]string{"status": "closed"}}, {"DELETE", "/api/v1/incidents/1", nil},
		} {
			expectStatus(t, a.request(t, operation.method, operation.path, operation.body, bad), 401)
		}
	}
	created := a.request(t, "POST", "/api/v1/incidents", validIncident(), token)
	expectStatus(t, created, 201)
	id := decode[model.Incident](t, created).ID
	expectStatus(t, a.request(t, "PATCH", fmt.Sprintf("/api/v1/incidents/%d/status", id), map[string]string{"status": "invalid"}, token), 400)
}

func TestSwaggerAndRequestBounds(t *testing.T) {
	a := newTestAPI(t)
	expectStatus(t, a.request(t, "GET", "/swagger/index.html", nil, ""), 200)
	document := a.request(t, "GET", "/swagger/doc.json", nil, "")
	expectStatus(t, document, 200)
	text := document.Body.String()
	for _, required := range []string{"BearerAuth", "/incidents/{id}/status", "/auth/login", "/incidents"} {
		if !strings.Contains(text, required) {
			t.Fatalf("Swagger is missing %s", required)
		}
	}
	if strings.Contains(text, "password_hash") || strings.Contains(text, "PasswordHash") {
		t.Fatal("Swagger exposes password hash")
	}
	token := a.loginEngineer(t)
	request := httptest.NewRequest("POST", "/api/v1/incidents", strings.NewReader(`{"title":"Large incident","priority":"low","description":"`+strings.Repeat("x", (1<<20)+1)+`"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	a.router.ServeHTTP(response, request)
	expectStatus(t, response, 413)
}

func TestJSONRequestFraming(t *testing.T) {
	if err := configureValidation(); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		var dto CreateIncidentDTO
		if bindJSON(c, &dto) {
			c.Status(http.StatusNoContent)
		}
	})
	valid := `{"title":"Gateway overheating","description":"Core temperature reached 85C","priority":"critical"}`
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"one object", valid, 204},
		{"trailing whitespace", valid + "\n  ", 204},
		{"second object", valid + " {}", 400},
		{"trailing null", valid + " null", 400},
		{"trailing invalid data", valid + " invalid", 400},
		{"oversized trailing whitespace", valid + strings.Repeat(" ", 1<<20), 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			expectStatus(t, response, tc.status)
		})
	}
}
