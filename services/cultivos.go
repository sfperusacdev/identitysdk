package services

import (
	"context"
	"log/slog"
	"net/url"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/sark_services/tareo"
	"github.com/sfperusacdev/identitysdk/xreq"
)

// Deprecated: use tareo.Variedad instead.
type TareoVariedadDto = tareo.Variedad

// Deprecated: use tareo.Cultivo instead.
type TareoCultivoDto = tareo.Cultivo

// Deprecated: use bridge.Tareo.GetCultivos instead.
func (s *ExternalBridgeService) GetCultivos(ctx context.Context, sucursal string) ([]TareoCultivoDto, error) {
	company, token := s.readCompanyAndToken(ctx)

	baseurl, err := identitysdk.GetTareoServiceURL(ctx, company)
	if err != nil {
		slog.Error("error trying to retrieve `tareo` service url", "error", err)
		return nil, err
	}

	var apiresponse struct {
		Type string            `json:"type"`
		Data []TareoCultivoDto `json:"data"`
	}

	queryParams := make(url.Values)
	queryParams.Set("sucursal", sucursal)

	if err := xreq.MakeRequest(
		ctx,
		baseurl,
		"/v1/cultivos",
		xreq.WithAuthorization(token),
		xreq.WithQueryParams(queryParams),
		xreq.WithUnmarshalResponseInto(&apiresponse),
	); err != nil {
		return nil, err
	}

	return apiresponse.Data, nil
}
