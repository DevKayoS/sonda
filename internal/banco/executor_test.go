package banco

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DevKayoS/sonda/internal/config"
	_ "modernc.org/sqlite"
)

// novoExecutorTeste troca o DSN do SQL Server por um arquivo sqlite: o executor so
// usa database/sql, entao o comportamento de limite/rollback/erro e o mesmo.
type executorTeste struct {
	*Executor
	conexao config.Conexao
}

func novoExecutorTeste(t *testing.T, limite int) executorTeste {
	t.Helper()
	e := novoExecutorComDriver("sqlite", limite, 2*time.Second)
	t.Cleanup(e.Fechar)

	c := config.Conexao{Servidor: "local", Banco: "teste", Usuario: "eu"}
	db, err := openSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	e.pools[c.Rotulo()] = db
	for _, q := range []string{
		"create table cliente (id integer, nome text, saldo real, obs text)",
		"insert into cliente values (1, 'Ana', 10.5, null), (2, 'Bia', 0, 'x'), (3, 'Caio', 7, null)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return executorTeste{e, c}
}

func TestRodar_DevolveColunasELinhas(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	r, err := e.Rodar(context.Background(), e.conexao, "select id, nome, obs from cliente order by id")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Conjuntos) != 1 {
		t.Fatalf("conjuntos = %d", len(r.Conjuntos))
	}
	c := r.Conjuntos[0]
	if strings.Join(c.Colunas, ",") != "id,nome,obs" || len(c.Linhas) != 3 {
		t.Fatalf("resultado inesperado: %+v", c)
	}
	if c.Linhas[0][1].Texto != "Ana" || !c.Linhas[0][2].Nulo || c.Linhas[1][2].Texto != "x" {
		t.Fatalf("celulas inesperadas: %+v", c.Linhas)
	}
}

func TestRodar_RespeitaLimite(t *testing.T) {
	e := novoExecutorTeste(t, 2)
	r, err := e.Rodar(context.Background(), e.conexao, "select * from cliente")
	if err != nil {
		t.Fatal(err)
	}
	if c := r.Conjuntos[0]; len(c.Linhas) != 2 || !c.Truncado {
		t.Fatalf("limite nao aplicado: %d linhas, truncado=%v", len(c.Linhas), c.Truncado)
	}
}

func TestRodar_BloqueiaEscritaSemTocarNoBanco(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	if _, err := e.Rodar(context.Background(), e.conexao, "delete from cliente"); err == nil {
		t.Fatal("delete deveria ser bloqueado")
	}
	r, err := e.Rodar(context.Background(), e.conexao, "select count(*) from cliente")
	if err != nil {
		t.Fatal(err)
	}
	if r.Conjuntos[0].Linhas[0][0].Texto != "3" {
		t.Fatalf("linhas sumiram: %+v", r.Conjuntos[0].Linhas)
	}
}

func TestRodar_ErroDoBancoVolta(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	_, err := e.Rodar(context.Background(), e.conexao, "select * from nao_existe")
	if err == nil || !strings.Contains(err.Error(), "nao_existe") {
		t.Fatalf("esperava erro citando a tabela, veio %v", err)
	}
}

func TestRodar_Cancelada(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	_, err := e.Rodar(ctx, e.conexao, "select * from cliente")
	if err == nil || !strings.Contains(err.Error(), "cancelada") {
		t.Fatalf("esperava cancelamento, veio %v", err)
	}
}

func TestTestar(t *testing.T) {
	e := novoExecutorTeste(t, 100)
	if err := e.Testar(context.Background(), e.conexao); err != nil {
		t.Fatal(err)
	}
}

func TestOcultarSenha(t *testing.T) {
	msg := `parse "sqlserver://u:p%40ss;w@h:1433": invalid port; senha p@ss;w`
	got := ocultarSenha(msg, "p@ss;w")
	if strings.Contains(got, "p@ss") || strings.Contains(got, "p%40ss") {
		t.Fatalf("senha vazou: %q", got)
	}
}

func TestRodar_LimiteNaoLeResultSetsSeguintes(t *testing.T) {
	e := novoExecutorTeste(t, 1)
	r, err := e.Rodar(context.Background(), e.conexao, "select * from cliente")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Conjuntos) != 1 || !r.Conjuntos[0].Truncado {
		t.Fatalf("esperava 1 conjunto truncado: %+v", r.Conjuntos)
	}
	// o pool continua usavel depois do cancelamento
	if _, err := e.Rodar(context.Background(), e.conexao, "select 1"); err != nil {
		t.Fatalf("pool quebrou apos truncar: %v", err)
	}
}
