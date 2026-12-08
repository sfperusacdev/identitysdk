package sark_services_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/sark_services/global"
	"github.com/sfperusacdev/identitysdk/sark_services/identity"
	"github.com/sfperusacdev/identitysdk/sark_services/tareo"
)

func TestCatalogosPorSucursal(t *testing.T) {
	ctx := identitysdk.CtxWithToken(identitysdk.CtxWithDomain(t.Context(), "acme"), "Bearer token")
	ctx = identitysdk.CtxWithSucursal(ctx, "01")
	env := identity.NewIdentityProvider()
	tareoClient := tareo.NewTareoService(env)
	globalClient := global.NewGlobalService(env, nil)
	prevToken := identitysdk.GetAccessToken()
	identitysdk.SetAccessToken("servicio")
	t.Cleanup(func() { identitysdk.SetAccessToken(prevToken) })
	for _, tc := range []struct {
		name, resource, path, sucursal, body string
		check                                func(*testing.T)
	}{
		{"actividades", "com.sfperusac.tareoapp", "/v1/integracion/actividades", "02",
			`{"data":[{"codigo":"A","es_rendimiento":true,"labores":[{"codigo":"L","actividad_codigo":"A"}]}]}`,
			func(t *testing.T) {
				got, err := tareoClient.GetActividades(t.Context(), "acme", "02")
				if err != nil || len(got) != 1 || !got[0].EsRendimiento || len(got[0].Labores) != 1 ||
					got[0].Labores[0].Codigo != "L" || got[0].Labores[0].ActividadCodigo != got[0].Codigo {
					t.Fatalf("actividades=%+v err=%v", got, err)
				}
			}},
		{"lotes", "com.sfperusac.tareoapp", "/v1/integracion/lotes", "02",
			`{"data":[{"codigo":"H","padre":"P","nivel":{"orden":2},"hierarchy":["P"],"consumidor":{"codigo":"C"}}]}`,
			func(t *testing.T) {
				got, err := tareoClient.GetLotes(t.Context(), "acme", "02")
				if err != nil || len(got) != 1 || got[0].Codigo != "H" || got[0].Padre == nil || *got[0].Padre != "P" ||
					got[0].Nivel == nil || got[0].Nivel.Orden != 2 || len(got[0].Hierarchy) != 1 ||
					got[0].RefConsumidor == nil || got[0].RefConsumidor.Codigo != "C" {
					t.Fatalf("lotes=%+v err=%v", got, err)
				}
			}},
		{"consumidores por empresa", "com.sfperusac.general", "/v1/integracion/consumidores", "",
			`{"data":[{"codigo":"C"}]}`, func(t *testing.T) {
				got, err := globalClient.ConsumidoresPorEmpresa(t.Context(), "acme")
				if err != nil || len(got) != 1 || got[0].Codigo != "C" {
					t.Fatalf("consumidores=%+v err=%v", got, err)
				}
			}},
		{"consumidores", "com.sfperusac.general", "/api/v1/consumidores", "01",
			`{"data":[{"codigo":"C"}]}`, func(t *testing.T) {
				got, err := globalClient.Consumidores(ctx)
				if err != nil || len(got) != 1 || got[0].Codigo != "C" {
					t.Fatalf("consumidores=%+v err=%v", got, err)
				}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/get-service-location":
					if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != tc.resource {
						t.Errorf("discovery inesperado: %s", r.URL)
					}
					fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
				case tc.path:
					if r.Method != http.MethodGet || r.URL.Query().Get("sucursal") != tc.sucursal {
						t.Error("método o sucursal incorrectos")
					}
					if tc.name == "consumidores" {
						if r.Header.Get("Authorization") != "Bearer token" {
							t.Error("se esperaba JWT")
						}
					} else if r.Header.Get("X-Access-Token") != "servicio" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("empresa") != "acme" {
						t.Error("empresa o credenciales de integración incorrectas")
					}
					fmt.Fprint(w, tc.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			previous := identitysdk.GetIdentityServer()
			identitysdk.SetIdentityServer(server.URL)
			defer identitysdk.SetIdentityServer(previous)
			tc.check(t)
		})
	}
}
