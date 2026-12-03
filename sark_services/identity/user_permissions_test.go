package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/sfperusacdev/identitysdk/configs"
)

func TestUsersByPermissions(t *testing.T) {
	for _, mode := range []string{"any", "all"} {
		t.Run(mode, func(t *testing.T) {
			for _, scenario := range []string{"success", "global scope", "http error", "invalid json"} {
				t.Run(scenario, func(t *testing.T) {
					branch := "01"
					if scenario == "global scope" {
						branch = "*"
					}
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method != http.MethodPost || r.URL.Path != "/_/api/v1/internal/system/users/by-permissions" || r.Header.Get("X-Access-Token") != "test-token" {
							t.Errorf("unexpected request: %s %s", r.Method, r.URL)
						}
						var body struct {
							CompanyCode string   `json:"company_code"`
							Sucursal    string   `json:"sucursal"`
							Mode        string   `json:"mode"`
							Permissions []string `json:"permissions"`
						}
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Error(err)
						}
						if body.CompanyCode != "acme" || body.Sucursal != branch || body.Mode != mode || !reflect.DeepEqual(body.Permissions, []string{"read", "write"}) {
							t.Errorf("unexpected body: %+v", body)
						}
						w.Header().Set("Content-Type", "application/json")
						switch scenario {
						case "http error":
							w.WriteHeader(http.StatusBadRequest)
							fmt.Fprint(w, `{"message":"invalid branch"}`)
						case "invalid json":
							fmt.Fprint(w, `{"data":`)
						default:
							fmt.Fprint(w, `{"data":[{"code":"acme.user","username":"acme.user"}]}`)
						}
					}))
					defer server.Close()
					service := NewIdentityService(&configs.GeneralServiceConfig{
						IdentityValue: server.URL, IdentityAccessTokenValue: "test-token",
					}, NewIdentityProvider())
					method := service.GetUsersByAnyPermission
					if mode == "all" {
						method = service.GetUsersByAllPermissions
					}
					users, err := method(t.Context(), " acme ", []string{"read", "write"}, " "+branch+" ")
					if scenario == "http error" || scenario == "invalid json" {
						if err == nil {
							t.Fatal("expected request error")
						}
						return
					}
					if err != nil || len(users) != 1 || users[0].Code != "acme.user" {
						t.Fatalf("users = %+v, err = %v", users, err)
					}
				})
			}
		})
	}
}

func TestUsersByPermissionsValidation(t *testing.T) {
	service := NewIdentityService(nil, NewIdentityProvider())
	for _, method := range []func(context.Context, string, []string, string) ([]UserAccount, error){
		service.GetUsersByAnyPermission, service.GetUsersByAllPermissions,
	} {
		users, err := method(t.Context(), "acme", nil, "01")
		if err != nil || users == nil || len(users) != 0 {
			t.Fatalf("empty list = %v, %v", users, err)
		}
		if _, err := method(t.Context(), "acme", []string{"read"}, ""); err == nil {
			t.Fatal("missing branch accepted")
		}
		if _, err := method(t.Context(), "", []string{"read"}, "01"); err == nil {
			t.Fatal("missing company accepted")
		}
		if _, err := method(t.Context(), "acme", []string{" "}, "01"); err == nil {
			t.Fatal("empty permission accepted")
		}
	}
}
