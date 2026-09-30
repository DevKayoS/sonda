//go:build integracao

package banco

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/DevKayoS/sonda/internal/config"
)

// Roda contra um SQL Server de verdade, para cobrir a leitura por mensagens do
// go-mssqldb que o sqlite nao tem:
//
//	SONDA_TESTE_HOST=localhost SONDA_TESTE_PORTA=14339 SONDA_TESTE_SENHA=... \
//	  go test -tags integracao ./internal/banco/
func conexaoIntegracao(t *testing.T) (*Executor, config.Conexao) {
	t.Helper()
	senha := os.Getenv("SONDA_TESTE_SENHA")
	if senha == "" {
		t.Skip("SONDA_TESTE_SENHA vazia")
	}
	porta, err := strconv.Atoi(os.Getenv("SONDA_TESTE_PORTA"))
	if err != nil {
		porta = config.PortaPadrao
	}
	c := config.Conexao{
		Servidor: "teste", Host: os.Getenv("SONDA_TESTE_HOST"), Porta: porta,
		Banco: "tempdb", Usuario: "sa", Senha: senha, TrustServerCertificate: true,
	}
	e := NovoExecutor(2, 10*time.Second)
	t.Cleanup(e.Fechar)
	return e, c
}

func TestIntegracao_EscreverContaSoDML(t *testing.T) {
	e, c := conexaoIntegracao(t)
	q := `declare @t table (id int);
insert into @t values (1), (2), (3);
update @t set id = id + 10 where id > 1;
select * from @t;
select 'depois' as fase`
	r, err := e.Escrever(context.Background(), c, q)
	if err != nil {
		t.Fatal(err)
	}
	if r.LinhasAfetadas != 5 {
		t.Fatalf("esperava 5 linhas afetadas (3 insert + 2 update), veio %d", r.LinhasAfetadas)
	}
	if len(r.Conjuntos) != 2 || !r.Conjuntos[0].Truncado || len(r.Conjuntos[0].Linhas) != 2 {
		t.Fatalf("conjuntos inesperados: %+v", r.Conjuntos)
	}
	if r.Conjuntos[1].Linhas[0][0].Texto != "depois" {
		t.Fatalf("segundo conjunto nao veio depois do truncado: %+v", r.Conjuntos[1])
	}
}

// preparar cria tabela e procedure direto pelo driver: a sonda nao roda DDL.
func preparar(t *testing.T, c config.Conexao) {
	t.Helper()
	db, err := sql.Open("sqlserver", c.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"drop table if exists dbo.sonda_t; create table dbo.sonda_t (id int)",
		"create or alter procedure dbo.sonda_p @id int as begin insert dbo.sonda_t values (@id); select count(*) as total from dbo.sonda_t end",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func totalSondaT(t *testing.T, e *Executor, c config.Conexao) string {
	t.Helper()
	r, err := e.Rodar(context.Background(), c, "select count(*) from dbo.sonda_t")
	if err != nil {
		t.Fatal(err)
	}
	return r.Conjuntos[0].Linhas[0][0].Texto
}

func TestIntegracao_ProcedureFazCommit(t *testing.T) {
	e, c := conexaoIntegracao(t)
	preparar(t, c)
	r, err := e.Escrever(context.Background(), c, "exec dbo.sonda_p @id = 7")
	if err != nil {
		t.Fatal(err)
	}
	if r.LinhasAfetadas != 1 || len(r.Conjuntos) != 1 || r.Conjuntos[0].Linhas[0][0].Texto != "1" {
		t.Fatalf("resultado inesperado: %+v", r)
	}
	if got := totalSondaT(t, e, c); got != "1" {
		t.Fatalf("procedure nao gravou: %s", got)
	}
}

func TestIntegracao_ErroDesfazOLote(t *testing.T) {
	e, c := conexaoIntegracao(t)
	preparar(t, c)
	_, err := e.Escrever(context.Background(), c, "insert dbo.sonda_t values (1); update dbo.nao_existe set a = 1")
	if err == nil {
		t.Fatal("esperava erro do servidor")
	}
	if got := totalSondaT(t, e, c); got != "0" {
		t.Fatalf("insert antes do erro ficou gravado: %s", got)
	}
}
