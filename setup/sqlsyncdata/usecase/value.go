package usecase

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
)

func normalizeValue(value any, column descriptor.TableColumn) (any, error) {
	if value == nil {
		if strings.EqualFold(strings.TrimSpace(column.ColumnNotNull), "not null") {
			return nil, fmt.Errorf("no permite null")
		}
		return nil, nil
	}
	kind := strings.ToLower(column.ColumnType)
	switch {
	case kind == "smallint" || kind == "integer" || kind == "bigint":
		var integer int64
		switch number := value.(type) {
		case json.Number:
			var err error
			integer, err = number.Int64()
			if err != nil {
				// Decimal/exponent notation is allowed only when exactly integral.
				// Fixed precision bounds memory and never rounds into an integer.
				exact, _, parseErr := big.ParseFloat(number.String(), 10, 256, big.ToNearestEven)
				if parseErr != nil || exact.Acc() != big.Exact {
					return nil, fmt.Errorf("requiere entero dentro del rango")
				}
				var accuracy big.Accuracy
				integer, accuracy = exact.Int64()
				if accuracy != big.Exact {
					return nil, fmt.Errorf("requiere entero dentro del rango")
				}
			}
		case int:
			integer = int64(number)
		case int16:
			integer = int64(number)
		case int32:
			integer = int64(number)
		case int64:
			integer = number
		case float64:
			if math.IsNaN(number) || math.IsInf(number, 0) ||
				math.Trunc(number) != number || number < -0x1p63 || number >= 0x1p63 {
				return nil, fmt.Errorf("requiere entero dentro del rango")
			}
			integer = int64(number)
		default:
			return nil, fmt.Errorf("requiere entero")
		}
		if kind == "smallint" && (integer < math.MinInt16 || integer > math.MaxInt16) ||
			kind == "integer" && (integer < math.MinInt32 || integer > math.MaxInt32) {
			return nil, fmt.Errorf("entero fuera de rango")
		}
		return integer, nil
	case kind == "boolean":
		if boolean, ok := value.(bool); ok {
			return boolean, nil
		}
		return nil, fmt.Errorf("requiere booleano")
	case kind == "real" || kind == "double precision" || strings.HasPrefix(kind, "numeric"):
		var number float64
		var err error
		switch v := value.(type) {
		case json.Number:
			number, err = strconv.ParseFloat(v.String(), 64)
		case float64:
			number = v
		case float32:
			number = float64(v)
		case int:
			number = float64(v)
		case int64:
			number = float64(v)
		default:
			return nil, fmt.Errorf("requiere número")
		}
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("número fuera de rango")
		}
		return number, nil
	case kind == "text" || kind == "uuid" || strings.HasPrefix(kind, "character"):
		if text, ok := value.(string); ok {
			return text, nil
		}
		return nil, fmt.Errorf("requiere texto")
	default:
		return value, nil
	}
}
