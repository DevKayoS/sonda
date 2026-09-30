package banco

import (
	"strings"
	"testing"
	"time"
)

func TestFormatar(t *testing.T) {
	data := time.Date(2026, 9, 30, 14, 5, 7, 123_000_000, time.UTC)
	guid := []byte{0x78, 0x56, 0x34, 0x12, 0x34, 0x12, 0x78, 0x56, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0}

	casos := []struct {
		nome   string
		valor  any
		tipo   string
		espera Celula
	}{
		{"nulo", nil, "INT", Celula{Texto: "NULL", Nulo: true}},
		{"string NULL nao e nulo", "NULL", "VARCHAR", Celula{Texto: "NULL"}},
		{"inteiro", int64(42), "INT", Celula{Texto: "42"}},
		{"float", 1.5, "FLOAT", Celula{Texto: "1.5"}},
		{"bit", true, "BIT", Celula{Texto: "1"}},
		{"decimal", []byte("123.4500"), "DECIMAL", Celula{Texto: "123.4500"}},
		{"guid", guid, "UNIQUEIDENTIFIER", Celula{Texto: "12345678-1234-5678-1234-56789ABCDEF0"}},
		{"binario", []byte{0x00, 0xff}, "VARBINARY", Celula{Texto: "0x00FF"}},
		{"datetime", data, "DATETIME", Celula{Texto: "2026-09-30 14:05:07.123"}},
		{"date", data, "DATE", Celula{Texto: "2026-09-30"}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := formatar(c.valor, c.tipo); got != c.espera {
				t.Fatalf("formatar = %+v, esperado %+v", got, c.espera)
			}
		})
	}
}

func TestFormatar_BinarioGrandeTrunca(t *testing.T) {
	grande := make([]byte, 200)
	got := formatar(grande, "VARBINARY").Texto
	if !strings.HasSuffix(got, "…") || len(got) != 2+maxBytesBinario*2+len("…") {
		t.Fatalf("binario grande nao truncou: %d chars", len(got))
	}
}
