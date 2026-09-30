package completar

import (
	"strings"
	"testing"

	"github.com/DevKayoS/sonda/internal/banco"
)

func indiceTeste() Indice {
	return NovoIndice(banco.Schema{Tabelas: []banco.Tabela{
		{Schema: "dbo", Nome: "tblContrato", Colunas: []banco.Coluna{
			{Nome: "ConId", Tipo: "int"}, {Nome: "ConValor", Tipo: "decimal"}, {Nome: "CliId", Tipo: "int"},
		}},
		{Schema: "dbo", Nome: "tblCliente", Colunas: []banco.Coluna{
			{Nome: "CliId", Tipo: "int"}, {Nome: "CliNome", Tipo: "varchar"},
		}},
		{Schema: "log", Nome: "tblEvento", Colunas: []banco.Coluna{{Nome: "EvtId", Tipo: "int"}}},
	}})
}

// sugerirNoCursor usa | como marca do cursor.
func sugerirNoCursor(t *testing.T, texto string, forcar bool) Pedido {
	t.Helper()
	i := strings.Index(texto, "|")
	if i < 0 {
		t.Fatal("texto sem |")
	}
	limpo := texto[:i] + texto[i+1:]
	return indiceTeste().Sugerir(limpo, len([]rune(texto[:i])), forcar)
}

func textos(p Pedido) []string {
	var out []string
	for _, s := range p.Sugestoes {
		out = append(out, s.Texto)
	}
	return out
}

func TestSugerir(t *testing.T) {
	casos := []struct {
		nome, texto string
		forcar      bool
		prefixo     string
		primeiras   []string
		naoTem      string
	}{
		{"tabela depois do from", "select * from tblC|", false, "tblC", []string{"tblCliente", "tblContrato"}, "ConId"},
		{"tabela por trecho", "select * from contr|", false, "contr", []string{"tblContrato"}, ""},
		{"tabela de outro schema leva prefixo", "select * from tblE|", false, "tblE", []string{"log.tblEvento"}, ""},
		{"schema ponto", "select * from log.|", false, "", []string{"tblEvento"}, "tblContrato"},
		{"alias ponto", "select c.| from tblContrato c", false, "", []string{"ConId", "ConValor", "CliId"}, "CliNome"},
		{"alias com AS e prefixo", "select x.Cli| from tblCliente as x", false, "Cli", []string{"CliId", "CliNome"}, ""},
		{"nome da tabela como qualificador", "select tblCliente.Cli|", false, "Cli", []string{"CliId", "CliNome"}, ""},
		{"colunas das tabelas citadas", "select Con| from tblContrato c join tblCliente k on k.CliId = c.CliId", false, "Con", []string{"ConId", "ConValor"}, "EvtId"},
		{"with nolock nao vira alias", "select w.| from tblContrato with (nolock)", false, "", nil, ""},
		{"palavra chave", "select * from tblContrato whe|", false, "whe", []string{"WHERE"}, ""},
		{"forcado sem prefixo", "select * from |", true, "", []string{"tblContrato", "tblCliente", "log.tblEvento"}, ""},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := sugerirNoCursor(t, c.texto, c.forcar)
			got := textos(p)
			if p.Prefixo != c.prefixo {
				t.Fatalf("prefixo = %q, esperado %q", p.Prefixo, c.prefixo)
			}
			if len(got) < len(c.primeiras) {
				t.Fatalf("sugestoes = %v, esperava comecar com %v", got, c.primeiras)
			}
			for i, esperado := range c.primeiras {
				if got[i] != esperado {
					t.Fatalf("sugestoes = %v, esperava comecar com %v", got, c.primeiras)
				}
			}
			for _, g := range got {
				if c.naoTem != "" && g == c.naoTem {
					t.Fatalf("%q nao deveria aparecer: %v", c.naoTem, got)
				}
			}
		})
	}
}

func TestSugerir_NaoAbre(t *testing.T) {
	casos := map[string]string{
		"prefixo curto":        "select * from t|",
		"dentro de string":     "select * from t where a = 'tblC|",
		"dentro de comentario": "select 1 -- tblC|",
		"ja completo":          "select * from tblCliente|",
		"alias de outro bloco": "select c.| from x\n\nselect 1 from tblContrato c",
	}
	for nome, texto := range casos {
		t.Run(nome, func(t *testing.T) {
			if p := sugerirNoCursor(t, texto, false); len(p.Sugestoes) != 0 {
				t.Fatalf("nao deveria sugerir: %v", textos(p))
			}
		})
	}
}

func TestSugerir_CursorForaDoTexto(t *testing.T) {
	ix := indiceTeste()
	_ = ix.Sugerir("select", 999, true)
	_ = ix.Sugerir("", -3, true)
}
