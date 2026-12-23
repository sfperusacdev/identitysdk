package contratos

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestPlanillasPorCodigos(t *testing.T) {
	t.Run("vacio sin conexion", func(t *testing.T) {
		var s *ContratosService
		got, err := s.PlanillasPorCodigos(t.Context(), nil)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("%v: %v", got, err)
		}
	})
	for _, tc := range []struct {
		name  string
		falla bool
	}{{"consulta por lotes", false}, {"error del servicio", true}} {
		t.Run(tc.name, func(t *testing.T) {
			codigos := make([]string, 1001)
			for i := range codigos {
				codigos[i] = fmt.Sprintf("acme.%d", i)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/get-service-location":
					fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
				case "/api/v1/trabajadores/planillas/por-codigos":
					var body struct{ Codigos []string }
					if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer token" || json.NewDecoder(r.Body).Decode(&body) != nil {
						t.Error("petición incorrecta")
					}
					switch len(body.Codigos) {
					case 1000:
						fmt.Fprint(w, `{"data":{"acme.0":"acme.P"}}`)
					case 1:
						if body.Codigos[0] != "acme.1000" {
							t.Error("último código incorrecto")
						}
						if tc.falla {
							w.WriteHeader(http.StatusServiceUnavailable)
							fmt.Fprint(w, `{"message":"error"}`)
							return
						}
						fmt.Fprint(w, `{"data":{"acme.1000":""}}`)
					default:
						t.Error("lote incorrecto")
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			prev := identitysdk.GetIdentityServer()
			identitysdk.SetIdentityServer(server.URL)
			defer identitysdk.SetIdentityServer(prev)
			ctx := identitysdk.CtxWithToken(identitysdk.CtxWithDomain(t.Context(), "acme"), "Bearer token")
			got, err := NewContratosService(identity.NewIdentityProvider()).PlanillasPorCodigos(ctx, append(codigos, codigos[0]))
			if tc.falla {
				if err == nil || got != nil {
					t.Fatalf("respuesta parcial: %v, %v", got, err)
				}
			} else if err != nil || !maps.Equal(got, map[string]string{"acme.0": "acme.P", "acme.1000": ""}) {
				t.Fatalf("%v: %v", got, err)
			}
		})
	}
}
