package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/entities"
	"github.com/stretchr/testify/require"
)

func TestNewEchoServerUsesDirectClientIP(t *testing.T) {
	e := newEchoServer(nil, nil, nil, nil, nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	c := e.NewContext(req, httptest.NewRecorder())
	if got := c.RealIP(); got != "192.0.2.1" {
		t.Fatalf("client IP = %q, want the direct peer", got)
	}
}

func TestProtectedRouteCORS(t *testing.T) {
	route := &DefaultHandler{Method: http.MethodPut, Path: "/productos", Handler: func(c echo.Context) error {
		t.Fatal("la solicitud sin JWT no debe llegar al handler")
		return nil
	}}
	authCalls := 0
	jwt := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			authCalls++
			return c.NoContent(http.StatusUnauthorized)
		}
	}
	e := newEchoServer([]Route{route}, jwt, nil, nil, nil, nil, nil)
	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, route.Path, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodPut)
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	rec := preflight("https://admin.example")
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	require.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), http.MethodPut)
	require.Equal(t, "authorization,content-type", rec.Header().Get("Access-Control-Allow-Headers"))
	require.Equal(t, "600", rec.Header().Get("Access-Control-Max-Age"))
	require.Zero(t, authCalls)

	req := httptest.NewRequest(http.MethodPut, route.Path, nil)
	req.Header.Set("Origin", "https://admin.example")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, 1, authCalls)
}

func TestNewTestContext(t *testing.T) {
	type contextKey struct{}
	parent := context.WithValue(context.Background(), contextKey{}, "parent-value")

	ctx := NewTestContext(parent)

	claims, ok := identitysdk.JwtClaims(ctx)
	require.True(t, ok)
	require.Equal(t, entities.Jwt{Empresa: testEmpresa, Username: testUsuario, Zona: "America/Lima"}, claims)

	session, ok := identitysdk.ReadSession(ctx)
	require.True(t, ok)
	require.Equal(t, entities.Session{
		Company:  testEmpresa,
		Username: testUsuario,
		Permissions: []entities.Permission{
			{ID: "admin", CompanyBrances: []string{testSucursal}},
		},
	}, session)
	require.Equal(t, testEmpresa, identitysdk.Empresa(ctx))
	_, sucursal := identitysdk.Empresa_Sucursal(ctx)
	require.Equal(t, testSucursal, sucursal)
	require.Equal(t, testUsuario, identitysdk.Username(ctx))
	require.Equal(t, testToken, identitysdk.Token(ctx))
	require.Equal(t, "test", identitysdk.RequestOrigin(ctx))
	zona, err := identitysdk.Tz(ctx)
	require.NoError(t, err)
	require.Equal(t, "America/Lima", zona.String())
	require.Equal(t, "parent-value", ctx.Value(contextKey{}))
}

func TestNewTestServerProvidesIdentityContext(t *testing.T) {
	server := NewTestServer(t, &DefaultHandler{
		Method: http.MethodGet,
		Path:   "/identity",
		Handler: func(c echo.Context) error {
			ctx := c.Request().Context()
			empresa, sucursal := identitysdk.Empresa_Sucursal(ctx)

			return c.JSON(http.StatusOK, map[string]string{
				"empresa":   empresa,
				"sucursal":  sucursal,
				"usuario":   identitysdk.Username(ctx),
				"token":     identitysdk.Token(ctx),
				"origin":    identitysdk.RequestOrigin(ctx),
				"test_flag": "true",
			})
		},
	})

	response, err := server.Client().Get(server.URL + "/identity")
	require.NoError(t, err)
	defer response.Body.Close()

	require.Equal(t, http.StatusOK, response.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
	require.Equal(t, testEmpresa, body["empresa"])
	require.Equal(t, testSucursal, body["sucursal"])
	require.Equal(t, testUsuario, body["usuario"])
	require.Equal(t, testToken, body["token"])
	require.Equal(t, "test", body["origin"])
}

func TestNewTestServerUsesRouteMiddlewares(t *testing.T) {
	server := NewTestServer(t, &DefaultSucursalHandler{
		Method: http.MethodGet,
		Path:   "/branch",
		Handler: func(c echo.Context) error {
			_, sucursal := identitysdk.Empresa_Sucursal(c.Request().Context())
			return c.String(http.StatusOK, sucursal)
		},
	})

	response, err := server.Client().Get(server.URL + "/branch")
	require.NoError(t, err)
	defer response.Body.Close()

	require.Equal(t, http.StatusOK, response.StatusCode)
}
