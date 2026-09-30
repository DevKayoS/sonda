package banco

import (
	"context"
	"strings"
	"testing"
)

func contarClientes(t *testing.T, e executorTeste, onde string) string {
	t.Helper()
	r, err := e.Rodar(context.Background(), e.conexao, "select count(*) from cliente "+onde)
	if err != nil {
		t.Fatal(err)
	}
	return r.Conjuntos[0].Linhas[0][0].Texto
}

func TestEscrever_FazCommitEContaLinhas(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	r, err := e.Escrever(context.Background(), e.conexao, "update cliente set saldo = 99 where id <= 2")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Escrita || r.LinhasAfetadas != 2 {
		t.Fatalf("esperava escrita com 2 linhas, veio %+v", r)
	}
	if got := contarClientes(t, e, "where saldo = 99"); got != "2" {
		t.Fatalf("update nao gravou: %s", got)
	}
}

func TestEscrever_ErroDesfazOLote(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	_, err := e.Escrever(context.Background(), e.conexao, "insert into cliente values (4, 'Duda', 1, null); insert into nao_existe values (1)")
	if err == nil || !strings.Contains(err.Error(), "nao_existe") {
		t.Fatalf("esperava erro citando a tabela, veio %v", err)
	}
	if got := contarClientes(t, e, ""); got != "3" {
		t.Fatalf("primeiro insert ficou gravado: %s linhas", got)
	}
}

func TestEscrever_BloqueiaDDL(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	if _, err := e.Escrever(context.Background(), e.conexao, "drop table cliente"); err == nil {
		t.Fatal("drop deveria ser bloqueado")
	}
	if got := contarClientes(t, e, ""); got != "3" {
		t.Fatalf("tabela mudou: %s", got)
	}
}

func TestEscrever_CanceladaNaoGrava(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	if _, err := e.Escrever(ctx, e.conexao, "delete from cliente"); err == nil {
		t.Fatal("esperava cancelamento")
	}
	if got := contarClientes(t, e, ""); got != "3" {
		t.Fatalf("delete cancelado gravou: %s", got)
	}
}
