package tareo

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sfperusacdev/identitysdk"
	bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"
)

func TestGetCultivos(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/get-service-location":
			if r.URL.Query().Get("company_code") != "acme" || r.URL.Query().Get("resource_code") != "com.sfperusac.tareoapp" {
				t.Errorf("unexpected discovery query: %s", r.URL.RawQuery)
			}
			fmt.Fprintf(w, `{"data":{"location":"http://%s"}}`, r.Host)
		case "/v1/integracion/cultivos":
			if r.Method != http.MethodGet || r.URL.Query().Get("empresa") != "acme" || r.URL.Query().Get("sucursal") != "01" ||
				r.Header.Get("X-Access-Token") != "service-token" || r.Header.Get("Authorization") != "" {
				t.Error("unexpected method, tenant or credentials")
			}
			fmt.Fprint(w, `{"data":[{"descripcion":"Palta","variedades":[{"codigo":"acme.H","descripcion":"Hass"}]}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	prev := identitysdk.GetIdentityServer()
	identitysdk.SetIdentityServer(server.URL)
	t.Cleanup(func() { identitysdk.SetIdentityServer(prev) })
	prevToken := identitysdk.GetAccessToken()
	identitysdk.SetAccessToken("service-token")
	t.Cleanup(func() { identitysdk.SetAccessToken(prevToken) })
	items, err := NewTareoService(bridgeidentity.NewIdentityProvider()).GetCultivos(t.Context(), "acme", "01")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Descripcion != "Palta" || len(items[0].Variedades) != 1 ||
		items[0].Variedades[0].Codigo != "acme.H" || items[0].Variedades[0].Descripcion != "Hass" {
		t.Fatalf("unexpected cultivos: %+v", items)
	}
}
