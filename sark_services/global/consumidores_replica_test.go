package global

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestConsumidoresParaReplica(t *testing.T) {
	for _, tc := range []struct {
		body         string
		status, want int
	}{
		{`{"data":[{"codigo":"acme.01.H","padre_codigo":"acme.P","deleted_at":"2022-01-01T00:00:00Z"}]}`, 200, 1},
		{`{"data":[]}`, 200, 0}, {`{}`, 200, -1}, {`{"data":null}`, 200, -1}, {`{}`, 503, -1},
	} {
		t.Run(fmt.Sprintf("%d/%s", tc.status, tc.body), func(t *testing.T) {
			hits := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/get-service-location":
					if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != "com.sfperusac.general" {
						t.Error(r.URL)
					}
					fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
				case "/api/v1/consumidores/replica":
					hits++
					if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer token" {
						t.Error("petición de réplica incorrecta")
					}
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			previous := identitysdk.GetIdentityServer()
			identitysdk.SetIdentityServer(server.URL)
			defer identitysdk.SetIdentityServer(previous)
			ctx := identitysdk.CtxWithToken(identitysdk.CtxWithSucursal(identitysdk.CtxWithDomain(t.Context(), "acme"), "01"), "Bearer token")
			rows, err := NewGlobalService(bridgeidentity.NewIdentityProvider(), nil).ConsumidoresParaReplica(ctx)
			if hits != 1 || (tc.want < 0) != (err != nil) || (err != nil && rows != nil) || (err == nil && (rows == nil || len(rows) != tc.want)) {
				t.Fatalf("hits=%d rows=%v err=%v", hits, rows, err)
			}
			if tc.want == 1 && (rows[0].DeletedAt == nil || rows[0].PadreCodigo == nil || *rows[0].PadreCodigo != "acme.P" || rows[0].Descripcion != nil) {
				t.Fatal(rows[0])
			}
		})
	}
}
