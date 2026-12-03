package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/sfperusacdev/identitysdk/xreq"
)

// GetUsersByAnyPermission returns enabled users with at least one permission in sucursal.
// Permissions include direct, group and dependency grants. An empty list returns no users.
// Sucursal "*" only matches every_subdomain grants and their dependencies.
func (s *IdentityService) GetUsersByAnyPermission(ctx context.Context, domain string, permissions []string, sucursal string) ([]UserAccount, error) {
	return s.getUsersByPermissions(ctx, domain, permissions, sucursal, "any")
}

// GetUsersByAllPermissions returns enabled users with every permission in sucursal.
// Permissions include direct, group and dependency grants. An empty list returns no users.
// Sucursal "*" requires every requested permission to have global scope.
func (s *IdentityService) GetUsersByAllPermissions(ctx context.Context, domain string, permissions []string, sucursal string) ([]UserAccount, error) {
	return s.getUsersByPermissions(ctx, domain, permissions, sucursal, "all")
}

func (s *IdentityService) getUsersByPermissions(ctx context.Context, domain string, permissions []string, sucursal, mode string) ([]UserAccount, error) {
	domain, sucursal = strings.TrimSpace(domain), strings.TrimSpace(sucursal)
	if domain == "" || sucursal == "" {
		return nil, errors.New("company and sucursal are required")
	}
	for _, permission := range permissions {
		if strings.TrimSpace(permission) == "" {
			return nil, errors.New("permission must not be empty")
		}
	}
	if len(permissions) == 0 {
		return []UserAccount{}, nil
	}
	var response struct {
		Data []UserAccount `json:"data"`
	}
	err := xreq.MakeRequest(ctx, s.conf.Identity(), "/_/api/v1/internal/system/users/by-permissions",
		xreq.WithMethod(http.MethodPost),
		xreq.WithAccessToken(s.conf.IdentityAccessToken()),
		xreq.WithJSONBody(struct {
			CompanyCode string   `json:"company_code"`
			Sucursal    string   `json:"sucursal"`
			Permissions []string `json:"permissions"`
			Mode        string   `json:"mode"`
		}{domain, sucursal, permissions, mode}),
		xreq.WithUnmarshalResponseInto(&response),
	)
	if err != nil {
		return nil, err
	}
	if response.Data == nil {
		return []UserAccount{}, nil
	}
	return response.Data, nil
}
