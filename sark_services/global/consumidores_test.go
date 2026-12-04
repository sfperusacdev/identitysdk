package global

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestSincronizarLotes(t *testing.T) {
	status, hits := http.StatusOK, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/get-service-location":
			fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
		case "/api/v1/consumidores/sync/lotes":
			hits++
			var body struct {
				Lotes []LoteConsumidor `json:"lotes"`
			}
			if r.Method != http.MethodPost || r.URL.Query().Get("sucursal") != "01" || r.Header.Get("Authorization") != "Bearer token" ||
				json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Lotes) != 2 || body.Lotes[0].PadreCodigo == nil || *body.Lotes[0].PadreCodigo != body.Lotes[1].Codigo {
				t.Error("petición de sincronización incorrecta")
			}
			w.WriteHeader(status)
			fmt.Fprint(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := identitysdk.GetIdentityServer()
	identitysdk.SetIdentityServer(server.URL)
	defer identitysdk.SetIdentityServer(previous)
	ctx := identitysdk.CtxWithToken(identitysdk.CtxWithSucursal(identitysdk.CtxWithDomain(t.Context(), "acme"), "01"), "Bearer token")
	s := NewGlobalService(bridgeidentity.NewIdentityProvider(), nil)
	padre := "acme.01.P"
	lotes := []LoteConsumidor{{Codigo: "acme.01.H", PadreCodigo: &padre}, {Codigo: padre}}
	if err := s.SincronizarLotes(ctx, lotes); err != nil {
		t.Fatal(err)
	}
	status = http.StatusBadRequest
	if err := s.SincronizarLotes(ctx, lotes); err == nil || hits != 2 {
		t.Fatalf("hits=%d err=%v", hits, err)
	}
}

func TestConsumidoresPorCodigos(t *testing.T) {
	codigos := make([]string, 1001)
	for i := range codigos {
		codigos[i] = fmt.Sprintf("acme.01.%d", i)
	}
	for _, tc := range []struct {
		name, secondBody string
		secondStatus     int
		wantError        bool
	}{
		{"dos lotes", `{"data":[{"codigo":"acme.01.1000","descripcion":"Baja"}]}`, 200, false},
		{"sin coincidencias en segundo lote", `{"data":[]}`, 200, false},
		{"error en segundo lote", `{"message":"error"}`, 503, true},
		{"segundo lote incompleto", `{}`, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hits := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/get-service-location":
					if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != "com.sfperusac.general" {
						t.Errorf("discovery incorrecto: %s", r.URL)
					}
					fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
				case "/api/v1/consumidores/por-codigos":
					hits++
					if r.Method != http.MethodPost || r.URL.Query().Get("sucursal") != "01" || r.Header.Get("Authorization") != "Bearer token" {
						t.Errorf("petición incorrecta: %s %s", r.Method, r.URL)
					}
					var body struct {
						Codigos []string `json:"codigos"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if hits == 1 {
						if !slices.Equal(body.Codigos, codigos[:1000]) {
							t.Error("primer lote incorrecto")
						}
						fmt.Fprint(w, `{"data":[{"codigo":"acme.01.0","descripcion":"Activo"}]}`)
						return
					}
					if !slices.Equal(body.Codigos, codigos[1000:]) {
						t.Error("segundo lote incorrecto")
					}
					w.WriteHeader(tc.secondStatus)
					fmt.Fprint(w, tc.secondBody)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			previous := identitysdk.GetIdentityServer()
			identitysdk.SetIdentityServer(server.URL)
			defer identitysdk.SetIdentityServer(previous)
			ctx := identitysdk.CtxWithDomain(t.Context(), "acme")
			ctx = identitysdk.CtxWithSucursal(ctx, "01")
			ctx = identitysdk.CtxWithToken(ctx, "Bearer token")
			service := NewGlobalService(bridgeidentity.NewIdentityProvider(), nil)
			got, err := service.ConsumidoresPorCodigos(ctx, append(slices.Clone(codigos), codigos[0]))
			if hits != 2 || (err != nil) != tc.wantError {
				t.Fatalf("hits=%d err=%v", hits, err)
			}
			if tc.wantError {
				if got != nil {
					t.Fatalf("resultado parcial: %v", got)
				}
				return
			}
			want := []ConsumidorHistorico{{Codigo: codigos[0], Descripcion: "Activo"}}
			if tc.name == "dos lotes" {
				want = append(want, ConsumidorHistorico{Codigo: codigos[1000], Descripcion: "Baja"})
			}
			if !slices.Equal(got, want) {
				t.Fatalf("resultado: %v", got)
			}
		})
	}
}
