package banco

import (
	"context"
	"fmt"
	"time"

	"github.com/DevKayoS/sonda/internal/config"
)

// Coluna e Tabela sao o que o autocomplete precisa saber do banco.
type Coluna struct {
	Nome string
	Tipo string
}

type Tabela struct {
	Schema  string
	Nome    string
	Colunas []Coluna
}

type Schema struct {
	Tabelas []Tabela
}

// consultaSchemaMSSQL traz tabelas e views com as colunas na ordem da tabela.
const consultaSchemaMSSQL = `SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, DATA_TYPE
FROM INFORMATION_SCHEMA.COLUMNS
ORDER BY TABLE_SCHEMA, TABLE_NAME, ORDINAL_POSITION`

// timeoutMinSchema: banco grande tem dezenas de milhares de colunas.
const timeoutMinSchema = 60 * time.Second

// CarregarSchema le todas as colunas visiveis para o usuario da conexao.
func (e *Executor) CarregarSchema(ctx context.Context, c config.Conexao) (Schema, error) {
	db, err := e.pool(c)
	if err != nil {
		return Schema{}, err
	}
	ctx, cancelar := context.WithTimeout(ctx, max(e.timeout, timeoutMinSchema))
	defer cancelar()

	rows, err := db.QueryContext(ctx, e.consultaSchema)
	if err != nil {
		return Schema{}, fmt.Errorf("ler schema de %s: %s", c.Rotulo(), ocultarSenha(err.Error(), c.Senha))
	}
	defer rows.Close()

	var s Schema
	for rows.Next() {
		var schema, tabela, coluna, tipo string
		if err := rows.Scan(&schema, &tabela, &coluna, &tipo); err != nil {
			return Schema{}, fmt.Errorf("ler schema de %s: %w", c.Rotulo(), err)
		}
		n := len(s.Tabelas)
		if n == 0 || s.Tabelas[n-1].Schema != schema || s.Tabelas[n-1].Nome != tabela {
			s.Tabelas = append(s.Tabelas, Tabela{Schema: schema, Nome: tabela})
			n++
		}
		s.Tabelas[n-1].Colunas = append(s.Tabelas[n-1].Colunas, Coluna{Nome: coluna, Tipo: tipo})
	}
	if err := rows.Err(); err != nil {
		return Schema{}, fmt.Errorf("ler schema de %s: %w", c.Rotulo(), err)
	}
	return s, nil
}
