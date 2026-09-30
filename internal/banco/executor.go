package banco

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/DevKayoS/sonda/internal/config"
	_ "github.com/microsoft/go-mssqldb"
)

// Conjunto e um result set: a consulta pode devolver varios (dois SELECTs).
type Conjunto struct {
	Colunas  []string
	Linhas   [][]Celula
	Truncado bool // parou no limite de linhas
}

type Resultado struct {
	Conjuntos []Conjunto
	Duracao   time.Duration
	// Escrita marca resultado de comando confirmado que fez commit.
	Escrita        bool
	LinhasAfetadas int64
}

// Executor guarda um pool por conexao para nao refazer login a cada consulta.
type Executor struct {
	driver         string
	consultaSchema string
	limite         int
	timeout        time.Duration

	mu    sync.Mutex
	pools map[string]*sql.DB
}

func NovoExecutor(limite int, timeout time.Duration) *Executor {
	return novoExecutorComDriver("sqlserver", limite, timeout)
}

func novoExecutorComDriver(driver string, limite int, timeout time.Duration) *Executor {
	return &Executor{
		driver:         driver,
		consultaSchema: consultaSchemaMSSQL,
		limite:         limite,
		timeout:        timeout,
		pools:          map[string]*sql.DB{},
	}
}

func (e *Executor) pool(c config.Conexao) (*sql.DB, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if db, ok := e.pools[c.Rotulo()]; ok {
		return db, nil
	}
	db, err := sql.Open(e.driver, c.DSN())
	if err != nil {
		// O erro de parse do driver imprime a URL inteira, senha junto.
		return nil, fmt.Errorf("abrir %s: %s", c.Rotulo(), ocultarSenha(err.Error(), c.Senha))
	}
	db.SetMaxOpenConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	e.pools[c.Rotulo()] = db
	return db, nil
}

// Testar confere login e acesso ao banco.
func (e *Executor) Testar(ctx context.Context, c config.Conexao) error {
	db, err := e.pool(c)
	if err != nil {
		return err
	}
	ctx, cancelar := context.WithTimeout(ctx, e.timeout)
	defer cancelar()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("conectar em %s: %s", c.Rotulo(), ocultarSenha(err.Error(), c.Senha))
	}
	return nil
}

// Rodar executa a consulta dentro de uma transacao que sempre sofre rollback:
// a guarda de palavras barra escrita antes, e o rollback e a segunda trava
// caso algo passe por ela.
func (e *Executor) Rodar(ctx context.Context, c config.Conexao, query string) (Resultado, error) {
	res, err := e.rodar(ctx, c, query)
	if err != nil {
		return Resultado{}, errors.New(ocultarSenha(err.Error(), c.Senha))
	}
	return res, nil
}

func (e *Executor) rodar(ctx context.Context, c config.Conexao, query string) (Resultado, error) {
	if err := ConferirSomenteLeitura(query); err != nil {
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
	defer tx.Rollback() //nolint:errcheck // rollback e proposital; o erro nao muda nada aqui

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return Resultado{}, erroDeContexto(ctx, err, e.timeout)
	}
	conjuntos, err := e.lerConjuntos(rows)
	if len(conjuntos) > 0 && conjuntos[len(conjuntos)-1].Truncado {
		// Parou no limite: cancelar manda o "attention" ao servidor, senao o
		// Close leria o resto da tabela ate o timeout.
		cancelar()
	}
	rows.Close()
	if err != nil {
		return Resultado{}, erroDeContexto(ctx, err, e.timeout)
	}
	return Resultado{Conjuntos: conjuntos, Duracao: time.Since(inicio)}, nil
}

// lerConjuntos para no primeiro result set truncado: os seguintes ficam de fora.
func (e *Executor) lerConjuntos(rows *sql.Rows) ([]Conjunto, error) {
	var conjuntos []Conjunto
	for {
		conj, err := e.lerConjunto(rows)
		if err != nil {
			return nil, err
		}
		// DECLARE/SET tambem abrem "result set" sem coluna nenhuma: nao mostra.
		if len(conj.Colunas) > 0 {
			conjuntos = append(conjuntos, conj)
		}
		if conj.Truncado {
			return conjuntos, nil
		}
		if !rows.NextResultSet() {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return conjuntos, nil
}

// lerConjunto para no limite e deixa o resto do result set sem ler.
func (e *Executor) lerConjunto(rows *sql.Rows) (Conjunto, error) {
	tipos, err := rows.ColumnTypes()
	if err != nil {
		return Conjunto{}, fmt.Errorf("ler colunas: %w", err)
	}
	conj := Conjunto{Colunas: make([]string, len(tipos))}
	for i, t := range tipos {
		conj.Colunas[i] = t.Name()
	}

	valores := make([]any, len(tipos))
	destino := make([]any, len(tipos))
	for i := range valores {
		destino[i] = &valores[i]
	}
	for rows.Next() {
		if len(conj.Linhas) >= e.limite {
			conj.Truncado = true
			break
		}
		if err := rows.Scan(destino...); err != nil {
			return Conjunto{}, fmt.Errorf("ler linha: %w", err)
		}
		linha := make([]Celula, len(valores))
		for i, v := range valores {
			linha[i] = formatar(v, tipos[i].DatabaseTypeName())
		}
		conj.Linhas = append(conj.Linhas, linha)
	}
	return conj, rows.Err()
}

// ocultarSenha tira a senha (crua e escapada na URL) de mensagem de erro.
func ocultarSenha(msg, senha string) string {
	if senha == "" {
		return msg
	}
	for _, forma := range []string{senha, url.QueryEscape(senha), url.PathEscape(senha), url.UserPassword("u", senha).String()[2:]} {
		if forma != "" {
			msg = strings.ReplaceAll(msg, forma, "***")
		}
	}
	return msg
}

// erroDeContexto troca o erro cru do driver por algo legivel quando a causa
// foi timeout ou cancelamento pelo usuario.
func erroDeContexto(ctx context.Context, err error, timeout time.Duration) error {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return fmt.Errorf("passou de %s — ajuste timeout_segundos na config se precisar", timeout)
	case context.Canceled:
		return fmt.Errorf("consulta cancelada")
	default:
		return err
	}
}

// Fechar encerra todos os pools.
func (e *Executor) Fechar() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for rotulo, db := range e.pools {
		db.Close()
		delete(e.pools, rotulo)
	}
}
