package global

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/sark_services/global/templates"
	bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestGlobalService_ObtenerMoneda(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		status     int
		wantError  bool
	}{
		{name: "moneda", status: 200, body: `{"data":{"codigo":"acme.PEN","nombre":"Sol","simbolo":"S/","decimales":2,"activo":true}}`},
		{name: "no encontrada", status: 404, body: `{"message":"No encontrada"}`, wantError: true},
		{name: "sin data", status: 200, body: `{}`, wantError: true},
		{name: "json inválido", status: 200, body: `{"data":`, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hits := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/get-service-location":
					if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != "com.sfperusac.general" {
						t.Errorf("discovery incorrecto: %s", r.URL)
					}
					fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
				case "/api/v1/monedas/PEN":
					hits++
					if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer token" || r.URL.Query().Has("sucursal") {
						t.Errorf("petición incorrecta: %s %s", r.Method, r.URL)
					}
					w.WriteHeader(tt.status)
					fmt.Fprint(w, tt.body)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			previous := identitysdk.GetIdentityServer()
			identitysdk.SetIdentityServer(server.URL)
			t.Cleanup(func() { identitysdk.SetIdentityServer(previous) })
			ctx := identitysdk.CtxWithDomain(t.Context(), "acme")
			ctx = identitysdk.CtxWithToken(ctx, "Bearer token")
			env := bridgeidentity.NewIdentityProvider()
			record, err := NewGlobalService(env, templates.NewTemplatesService(env)).ObtenerMoneda(ctx, "PEN")
			if (err != nil) != tt.wantError || hits != 1 {
				t.Fatalf("error=%v, hits=%d", err, hits)
			}
			if err == nil && (record.Codigo != "acme.PEN" || record.Decimales != 2) {
				t.Fatalf("moneda=%+v", record)
			}
		})
	}
}

func TestGlobalService_ObtenerMonedaRechazaEmpresaAjena(t *testing.T) {
	ctx := identitysdk.CtxWithDomain(t.Context(), "acme")
	env := bridgeidentity.NewIdentityProvider()
	_, err := NewGlobalService(env, templates.NewTemplatesService(env)).ObtenerMoneda(ctx, "otra.PEN")
	if err == nil {
		t.Fatal("aceptó una moneda de otra empresa")
	}
}
