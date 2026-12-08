package contratos

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestTrabajadoresPorEmpresaSinSesion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/get-service-location":
			if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != "com.sfperusac.contratos" {
				t.Error("discovery incorrecto")
			}
			fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
		case "/v1/integracion/trabajadores":
			if r.Method != http.MethodGet || r.URL.Query().Get("empresa") != "acme" || r.URL.Query().Get("incluir_inactivos") != "yes" || r.Header.Get("X-Access-Token") != "servicio" || r.Header.Get("Authorization") != "" {
				t.Error("solicitud de integración incorrecta")
			}
			fmt.Fprint(w, `{"data":[{"trabajador_codigo":"acme.1","codigo_unico":"acme.1","trabajador_name":"Ana"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	prevURL, prevToken := identitysdk.GetIdentityServer(), identitysdk.GetAccessToken()
	identitysdk.SetIdentityServer(server.URL)
	identitysdk.SetAccessToken("servicio")
	t.Cleanup(func() { identitysdk.SetIdentityServer(prevURL); identitysdk.SetAccessToken(prevToken) })
	rows, err := NewContratosService(identity.NewIdentityProvider()).TrabajadoresPorEmpresa(t.Context(), "acme", true)
	if err != nil || len(rows) != 1 || rows[0] != (TrabajadorActivoDTO{"acme.1", "acme.1", "Ana"}) {
		t.Fatalf("personal=%+v err=%v", rows, err)
	}
}
