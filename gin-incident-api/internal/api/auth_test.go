package api

import (
	"strings"
	"testing"

	"gin-incident-api/internal/auth"
	"gin-incident-api/internal/model"

	"golang.org/x/crypto/bcrypt"
)

func TestRegistrationAndLogin(t *testing.T) {
	a := newTestAPI(t)
	credentials := map[string]string{"email": "Engineer@example.com", "password": "test-password-123"}
	response := a.request(t, "POST", "/api/v1/auth/register", credentials, "")
	expectStatus(t, response, 201)
	if strings.Contains(response.Body.String(), "password") || strings.Contains(response.Body.String(), "$2a$") {
		t.Fatal("Registration exposed a password or hash")
	}
	user := decode[model.User](t, response)
	if user.ID == 0 || user.Email != "engineer@example.com" {
		t.Fatal("Unexpected registration response")
	}
	var stored model.User
	if err := a.db.First(&stored, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash == credentials["password"] || bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(credentials["password"])) != nil {
		t.Fatal("Password was not stored as a valid bcrypt hash")
	}
	expectStatus(t, a.request(t, "POST", "/api/v1/auth/register", credentials, ""), 409)
	login := a.request(t, "POST", "/api/v1/auth/login", credentials, "")
	expectStatus(t, login, 200)
	claims, err := auth.Parse(a.secret, decode[TokenResponse](t, login).Token)
	if err != nil || claims.UserID != user.ID {
		t.Fatal("Login did not return a valid user token")
	}
	for _, bad := range []map[string]string{{"email": "engineer@example.com", "password": "wrong-password"}, {"email": "missing@example.com", "password": "test-password-123"}} {
		response = a.request(t, "POST", "/api/v1/auth/login", bad, "")
		expectStatus(t, response, 401)
		if decode[ErrorResponse](t, response).Error != "Invalid email or password" {
			t.Fatal("Login leaked account existence")
		}
	}
}

func TestCredentialValidation(t *testing.T) {
	a := newTestAPI(t)
	for name, body := range map[string]map[string]string{
		"invalid email":       {"email": "invalid", "password": "test-password-123"},
		"short password":      {"email": "engineer@example.com", "password": "12345"},
		"password byte limit": {"email": "engineer@example.com", "password": strings.Repeat("界", 25)},
		"missing password":    {"email": "engineer@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			response := a.request(t, "POST", "/api/v1/auth/register", body, "")
			expectStatus(t, response, 400)
			if len(decode[ErrorResponse](t, response).Fields) == 0 {
				t.Fatal("Expected field-level validation errors")
			}
		})
	}
	var count int64
	if err := a.db.Model(&model.User{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("Invalid credentials created a user")
	}
}
