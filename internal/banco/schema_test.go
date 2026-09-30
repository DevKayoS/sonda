package banco

import (
	"context"
	"testing"
)

// consultaSchemaSQLite imita o INFORMATION_SCHEMA para o teste.
const consultaSchemaSQLite = `SELECT 'main', m.name, p.name, p.type
FROM sqlite_master m JOIN pragma_table_info(m.name) p
WHERE m.type = 'table' ORDER BY m.name, p.cid`

func TestCarregarSchema(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	e.consultaSchema = consultaSchemaSQLite
	if _, err := e.pools[e.conexao.Rotulo()].Exec("create table boleto (bolId integer, valor real)"); err != nil {
		t.Fatal(err)
	}
	s, err := e.CarregarSchema(context.Background(), e.conexao)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Tabelas) != 2 || s.Tabelas[0].Nome != "boleto" || s.Tabelas[1].Nome != "cliente" {
		t.Fatalf("tabelas = %+v", s.Tabelas)
	}
	if got := s.Tabelas[1].Colunas; len(got) != 4 || got[0].Nome != "id" || got[1].Nome != "nome" {
		t.Fatalf("colunas de cliente = %+v", got)
	}
}
