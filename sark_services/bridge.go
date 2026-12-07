package sark_services

import (
	"github.com/sfperusacdev/identitysdk/sark_services/asistencia"
	"github.com/sfperusacdev/identitysdk/sark_services/contratos"
	"github.com/sfperusacdev/identitysdk/sark_services/global"
	identityservice "github.com/sfperusacdev/identitysdk/sark_services/identity"
	"github.com/sfperusacdev/identitysdk/sark_services/storage"
	"github.com/sfperusacdev/identitysdk/sark_services/tareo"
	"github.com/sfperusacdev/identitysdk/sark_services/variables"
)

type SarkBridgeService struct {
	Env        identityservice.IdentityProvider
	Identity   *identityservice.IdentityService
	Variables  *variables.VariablesService
	Storage    *storage.StorageService
	Asistencia *asistencia.AsistenciaService
	Global     *global.GlobalService
	Contratos  *contratos.ContratosService
	Tareo      *tareo.TareoService
}

func NewSarkBridgeService(
	Env identityservice.IdentityProvider,
	Identity *identityservice.IdentityService,
	Variables *variables.VariablesService,
	Storage *storage.StorageService,
	Asistencia *asistencia.AsistenciaService,
	Global *global.GlobalService,
	Contratos *contratos.ContratosService,
	Tareo *tareo.TareoService,
) *SarkBridgeService {
	return &SarkBridgeService{
		Env:        Env,
		Identity:   Identity,
		Variables:  Variables,
		Storage:    Storage,
		Asistencia: Asistencia,
		Global:     Global,
		Contratos:  Contratos,
		Tareo:      Tareo,
	}
}
