package banco

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/DevKayoS/sonda/internal/config"
	"github.com/golang-sql/sqlexp"
)

// Escrever roda INSERT, UPDATE, DELETE, MERGE ou procedure que o usuario ja
// confirmou na tela, e faz commit. Erro, timeout ou cancelamento no meio
// desfazem tudo: o lote inteiro entra ou nada entra.
func (e *Executor) Escrever(ctx context.Context, c config.Conexao, query string) (Resultado, error) {
	res, err := e.escrever(ctx, c, query)
	if err != nil {
		return Resultado{}, errors.New(ocultarSenha(err.Error(), c.Senha))
	}
	return res, nil
}

func (e *Executor) escrever(ctx context.Context, c config.Conexao, query string) (Resultado, error) {
	if _, err := Classificar(query); err != nil {
		return Resultado{}, err
	}
	db, err := e.pool(c)
	if err != nil {
		return Resultado{}, err
	}

	ctx, cancelar := context.WithTimeout(ctx, e.timeout)
	defer cancelar()
	inicio := time.Now()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		if ctx.Err() != nil {
			return Resultado{}, erroDeContexto(ctx, err, e.timeout)
		}
		return Resultado{}, fmt.Errorf("conectar em %s: %w", c.Rotulo(), err)
	}
	defer tx.Rollback() //nolint:errcheck // depois do commit nao faz nada; antes, desfaz o lote

	conjuntos, afetadas, err := e.executarEscrita(ctx, tx, query)
	if err != nil {
		return Resultado{}, fmt.Errorf("rollback, nada foi gravado: %w", erroDeContexto(ctx, err, e.timeout))
	}
	if err := tx.Commit(); err != nil {
		// A conexao pode cair depois do servidor gravar: nao da para afirmar nada.
		return Resultado{}, fmt.Errorf("commit falhou — confira no banco se gravou: %w", erroDeContexto(ctx, err, e.timeout))
	}
	return Resultado{Conjuntos: conjuntos, Duracao: time.Since(inicio), Escrita: true, LinhasAfetadas: afetadas}, nil
}

// executarEscrita no SQL Server le pelas mensagens do driver, que trazem as
// linhas afetadas de cada comando e os result sets que a procedure devolve.
// Outros drivers (o sqlite dos testes) so tem a contagem via Exec.
func (e *Executor) executarEscrita(ctx context.Context, tx *sql.Tx, query string) ([]Conjunto, int64, error) {
	if e.driver != "sqlserver" {
		r, err := tx.ExecContext(ctx, query)
		if err != nil {
			return nil, 0, err
		}
		afetadas, err := r.RowsAffected()
		return nil, afetadas, err
	}

	retorno := &sqlexp.ReturnMessage{}
	rows, err := tx.QueryContext(ctx, query, retorno)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	return e.lerMensagens(ctx, rows, retorno)
}

// lerMensagens separa a contagem de SELECT (que o driver tambem manda como
// "linhas afetadas") da contagem de INSERT/UPDATE/DELETE: so conta quando o
// comando nao abriu result set.
func (e *Executor) lerMensagens(ctx context.Context, rows *sql.Rows, retorno *sqlexp.ReturnMessage) ([]Conjunto, int64, error) {
	var (
		conjuntos []Conjunto
		afetadas  int64
		emSelect  bool
	)
	for ativo := true; ativo; {
		switch m := retorno.Message(ctx).(type) {
		case sqlexp.MsgNext:
			conj, err := e.lerConjunto(rows)
			if err != nil {
				return nil, 0, err
			}
			// Passou do limite: le o resto sem guardar, senao o lote nao termina e
			// nao da para fazer commit.
			for conj.Truncado && rows.Next() {
			}
			if len(conj.Colunas) > 0 {
				conjuntos = append(conjuntos, conj)
			}
			emSelect = true
		case sqlexp.MsgRowsAffected:
			if !emSelect {
				afetadas += m.Count
			}
		case sqlexp.MsgNextResultSet:
			emSelect = false
			ativo = rows.NextResultSet()
		case sqlexp.MsgError:
			return nil, 0, m.Error
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return conjuntos, afetadas, nil
}
