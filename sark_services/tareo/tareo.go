package tareo

import bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"

type TareoService struct {
	env bridgeidentity.IdentityProvider
}

func NewTareoService(env bridgeidentity.IdentityProvider) *TareoService {
	return &TareoService{env: env}
}
