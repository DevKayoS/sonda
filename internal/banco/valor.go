package banco

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	mssql "github.com/microsoft/go-mssqldb"
)

// Celula e um valor ja convertido para texto. Nulo fica separado para o NULL
// do banco nao se confundir com a string "NULL".
type Celula struct {
	Texto string
	Nulo  bool
}

// maxBytesBinario limita quanto de um varbinary vira hex na tela.
const maxBytesBinario = 64

// formatar converte o valor do driver no texto que aparece na grade.
// tipoBanco e o DatabaseTypeName da coluna ("UNIQUEIDENTIFIER", "DATE"...).
func formatar(v any, tipoBanco string) Celula {
	switch x := v.(type) {
	case nil:
		return Celula{Texto: "NULL", Nulo: true}
	case []byte:
		return Celula{Texto: formatarBytes(x, tipoBanco)}
	case time.Time:
		return Celula{Texto: formatarData(x, tipoBanco)}
	case string:
		return Celula{Texto: x}
	case bool:
		if x {
			return Celula{Texto: "1"}
		}
		return Celula{Texto: "0"}
	case int64:
		return Celula{Texto: strconv.FormatInt(x, 10)}
	case float64:
		return Celula{Texto: strconv.FormatFloat(x, 'f', -1, 64)}
	case float32:
		return Celula{Texto: strconv.FormatFloat(float64(x), 'f', -1, 32)}
	default:
		return Celula{Texto: fmt.Sprint(x)}
	}
}

func formatarBytes(b []byte, tipoBanco string) string {
	if tipoBanco == "UNIQUEIDENTIFIER" && len(b) == 16 {
		var u mssql.UniqueIdentifier
		if err := u.Scan(b); err == nil {
			return u.String()
		}
	}
	// DECIMAL e MONEY chegam como []byte com o numero em texto.
	if textoLegivel(b) {
		return string(b)
	}
	if len(b) > maxBytesBinario {
		return "0x" + strings.ToUpper(hex.EncodeToString(b[:maxBytesBinario])) + "…"
	}
	return "0x" + strings.ToUpper(hex.EncodeToString(b))
}

func textoLegivel(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func formatarData(t time.Time, tipoBanco string) string {
	switch tipoBanco {
	case "DATE":
		return t.Format("2006-01-02")
	case "TIME":
		return t.Format("15:04:05.000")
	case "DATETIMEOFFSET":
		return t.Format("2006-01-02 15:04:05.000 -07:00")
	default:
		return t.Format("2006-01-02 15:04:05.000")
	}
}
