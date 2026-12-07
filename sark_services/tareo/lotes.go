package tareo

import "context"

type LoteNivel struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
	Orden       int    `json:"orden"`
}

type LoteConsumidor struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
}

type Lote struct {
	Codigo        string          `json:"codigo"`
	Descripcion   string          `json:"descripcion"`
	Padre         *string         `json:"padre"`
	Nivel         *LoteNivel      `json:"nivel"`
	Hierarchy     []string        `json:"hierarchy"`
	RefConsumidor *LoteConsumidor `json:"consumidor"`
}

func (s *TareoService) GetLotes(ctx context.Context, sucursal string) ([]Lote, error) {
	return list[Lote](ctx, s, sucursal, "/api/v1/lotes")
}
