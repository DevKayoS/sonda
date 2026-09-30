// Package banco executa as consultas da sonda no SQL Server.
package banco

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// palavrasProibidas sao os comandos que escrevem, mudam schema, chamam codigo
// arbitrario ou saem do servidor. Qualquer uma delas fora de comentario, string
// ou identificador entre colchetes tira a consulta do caminho de leitura: ou
// vira escrita com confirmacao, ou cai em sempreBloqueadas.
var palavrasProibidas = map[string]bool{
	"INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true,
	"DROP": true, "ALTER": true, "CREATE": true, "TRUNCATE": true,
	"EXEC": true, "EXECUTE": true, "SP_EXECUTESQL": true,
	"GRANT": true, "REVOKE": true, "DENY": true,
	"BACKUP": true, "RESTORE": true, "DBCC": true, "SHUTDOWN": true, "KILL": true,
	"BULK": true, "OPENROWSET": true, "OPENQUERY": true, "OPENDATASOURCE": true,
	"COMMIT": true, "RECONFIGURE": true, "DISABLE": true, "ENABLE": true,
	"WRITETEXT": true, "UPDATETEXT": true, "SETUSER": true, "REVERT": true, "OPEN": true,
}

// primeirasPermitidas: o T-SQL aceita chamar procedure sem EXEC quando ela e o
// primeiro comando do lote (`xp_cmdshell 'x'`). Por isso o lote tem que abrir
// com um comando de leitura conhecido.
var primeirasPermitidas = map[string]bool{
	"SELECT": true, "WITH": true, "DECLARE": true, "SET": true, "IF": true, "PRINT": true, "USE": true,
}

// sempreBloqueadas nao rodam nem com confirmacao: mudam schema, permissao ou o
// servidor, ou mexem na transacao que a sonda abre em volta da consulta.
var sempreBloqueadas = map[string]bool{
	"DROP": true, "ALTER": true, "CREATE": true, "TRUNCATE": true,
	"GRANT": true, "REVOKE": true, "DENY": true,
	"BACKUP": true, "RESTORE": true, "DBCC": true, "SHUTDOWN": true, "KILL": true,
	"BULK": true, "OPENROWSET": true, "OPENQUERY": true, "OPENDATASOURCE": true,
	"RECONFIGURE": true, "DISABLE": true, "ENABLE": true, "SETUSER": true, "REVERT": true,
	"COMMIT": true, "ROLLBACK": true, "SP_EXECUTESQL": true,
}

// procsBloqueadas sao prefixos de procedures de sistema que mexem em login,
// permissao, schema ou rodam texto arbitrario (sp_MSforeachtable 'drop table ?').
var procsBloqueadas = []string{
	"XP_", "SP_OA", "SP_MSFOREACH", "SP_ADD", "SP_DROP", "SP_GRANT", "SP_REVOKE", "SP_DENY",
	"SP_CONFIGURE", "SP_RENAME", "SP_PASSWORD", "SP_SETAPPROLE", "SP_CHANGEDBOWNER",
}

// Tipo diz como a consulta pode rodar.
type Tipo int

const (
	// Leitura roda direto, dentro de transacao com rollback.
	Leitura Tipo = iota
	// Escrita so roda depois de confirmada, e faz commit.
	Escrita
)

// ErrVazia e devolvido quando so ha espaco e comentario.
var ErrVazia = errors.New("consulta vazia")

// ConferirSomenteLeitura barra a consulta que tenta escrever. SELECT ... INTO
// so passa quando o destino e tabela temporaria (#tmp), que morre com a sessao.
func ConferirSomenteLeitura(query string) error {
	palavras := palavrasDoCodigo(query)
	if len(palavras) == 0 {
		return ErrVazia
	}
	if primeira := strings.ToUpper(palavras[0]); !primeirasPermitidas[primeira] {
		return fmt.Errorf("%s bloqueado: a consulta tem que comecar com SELECT, WITH, DECLARE, SET ou IF", primeira)
	}
	for i, p := range palavras {
		if err := conferirPalavra(palavras, i, p); err != nil {
			return err
		}
	}
	return nil
}

// Classificar separa leitura de escrita. Escrita (INSERT, UPDATE, DELETE,
// MERGE, procedure) volta sem erro para a tela pedir confirmacao; DDL,
// permissao, xp_ e controle de transacao voltam com erro sempre.
func Classificar(query string) (Tipo, error) {
	tokens := tokensDoCodigo(query, comPontuacao)
	if len(palavrasDoCodigo(query)) == 0 {
		return Leitura, ErrVazia
	}
	for i, t := range tokens {
		if err := conferirSempreBloqueada(tokens, i, t); err != nil {
			return Leitura, err
		}
	}
	if ConferirSomenteLeitura(query) != nil {
		return Escrita, nil
	}
	return Leitura, nil
}

func conferirSempreBloqueada(tokens []string, i int, t string) error {
	maiuscula := strings.ToUpper(t)
	proxima := ""
	if i+1 < len(tokens) {
		proxima = strings.ToUpper(tokens[i+1])
	}
	for _, parte := range partesDaPalavra(maiuscula) {
		if sempreBloqueadas[parte] || temPrefixo(parte, procsBloqueadas) {
			return fmt.Errorf("%s bloqueado: a sonda nao roda DDL, permissao, procedure de sistema nem controle de transacao", parte)
		}
	}
	switch {
	case (maiuscula == "EXEC" || maiuscula == "EXECUTE") && proxima == "(":
		// EXEC('...') roda texto que a guarda nao enxerga.
		return fmt.Errorf("%s(...) bloqueado: SQL dinamico passaria por fora da guarda", maiuscula)
	case (maiuscula == "BEGIN" || maiuscula == "SAVE") && (proxima == "TRAN" || proxima == "TRANSACTION" || proxima == "DISTRIBUTED"):
		return fmt.Errorf("%s %s bloqueado: a sonda ja abre e fecha a transacao", maiuscula, proxima)
	}
	return nil
}

func temPrefixo(p string, prefixos []string) bool {
	for _, prefixo := range prefixos {
		if strings.HasPrefix(p, prefixo) {
			return true
		}
	}
	return false
}

// Comandos lista o verbo e o alvo de cada escrita do lote ("UPDATE tblX",
// "EXEC dbo.p"), para a confirmacao mostrar tudo que vai rodar mesmo quando a
// consulta nao cabe na caixa.
func Comandos(query string) []string {
	tokens := tokensDoCodigo(query, comNomes)
	var comandos []string
	for i, t := range tokens {
		verbo := strings.ToUpper(t)
		switch verbo {
		case "INSERT", "UPDATE", "DELETE", "MERGE", "EXEC", "EXECUTE":
		default:
			continue
		}
		if i > 0 && strings.EqualFold(tokens[i-1], "THEN") {
			continue
		}
		comandos = append(comandos, verbo+" "+alvo(tokens[i+1:]))
	}
	if len(comandos) == 0 {
		// Procedure chamada sem EXEC, como primeiro comando do lote.
		if palavras := palavrasDoCodigo(query); len(palavras) > 0 {
			comandos = append(comandos, "EXEC "+palavras[0])
		}
	}
	return comandos
}

// alvo pula INTO/FROM/TOP (n) e devolve a primeira palavra depois deles.
func alvo(tokens []string) string {
	for i := 0; i < len(tokens); i++ {
		switch strings.ToUpper(tokens[i]) {
		case "INTO", "FROM", "TOP", "(", ")":
			continue
		}
		if i > 0 && strings.EqualFold(tokens[i-1], "(") {
			continue // o n de TOP (n)
		}
		return tokens[i]
	}
	return "?"
}

// SemWhere avisa quando algum UPDATE ou DELETE do lote nao tem WHERE e vai
// pegar a tabela inteira. E so aviso para a confirmacao, nao bloqueio.
func SemWhere(query string) bool {
	tokens := tokensDoCodigo(query, comPontuacao)
	for i, t := range tokens {
		maiuscula := strings.ToUpper(t)
		if maiuscula != "UPDATE" && maiuscula != "DELETE" {
			continue
		}
		// WHEN MATCHED THEN UPDATE/DELETE do MERGE nao leva WHERE.
		if i > 0 && strings.EqualFold(tokens[i-1], "THEN") {
			continue
		}
		if profundidade(tokens[:i]) == 0 && !temWhereNoComando(tokens[i+1:]) {
			return true
		}
	}
	return false
}

// iniciosDeComando sao as palavras que, fora de parenteses, comecam outro
// comando e encerram o UPDATE/DELETE anterior mesmo sem ponto e virgula.
var iniciosDeComando = map[string]bool{
	"UPDATE": true, "DELETE": true, "INSERT": true, "SELECT": true, "MERGE": true,
	"EXEC": true, "EXECUTE": true, "DECLARE": true, "IF": true, "PRINT": true, "WITH": true,
}

func temWhereNoComando(tokens []string) bool {
	nivel := 0
	for _, t := range tokens {
		switch maiuscula := strings.ToUpper(t); {
		case t == "(":
			nivel++
		case t == ")":
			nivel--
		case nivel > 0:
		case maiuscula == "WHERE":
			return true
		case t == ";" || iniciosDeComando[maiuscula]:
			return false
		}
	}
	return false
}

func profundidade(tokens []string) int {
	nivel := 0
	for _, t := range tokens {
		switch t {
		case "(":
			nivel++
		case ")":
			nivel--
		}
	}
	return nivel
}

func conferirPalavra(palavras []string, i int, p string) error {
	maiuscula := strings.ToUpper(p)
	for _, parte := range partesDaPalavra(maiuscula) {
		if palavrasProibidas[parte] || strings.HasPrefix(parte, "SP_") || strings.HasPrefix(parte, "XP_") {
			return fmt.Errorf("%s bloqueado: a sonda so roda consulta de leitura", parte)
		}
	}
	proxima := ""
	if i+1 < len(palavras) {
		proxima = strings.ToUpper(palavras[i+1])
	}
	switch {
	case maiuscula == "INTO" && (!strings.HasPrefix(proxima, "#") || strings.HasPrefix(proxima, "##")):
		return errors.New("INTO bloqueado: so e permitido SELECT ... INTO #temporaria (## e visivel para outras sessoes)")
	case maiuscula == "NEXT" && proxima == "VALUE":
		return errors.New("NEXT VALUE FOR bloqueado: consome a sequence mesmo com rollback")
	}
	return nil
}

// partesDaPalavra separa o que o T-SQL separa: numero colado em palavra-chave
// (`1DELETE` vira 1 e DELETE). Palavra que nao comeca com digito fica inteira.
func partesDaPalavra(p string) []string {
	if p == "" || !unicode.IsDigit(rune(p[0])) {
		return []string{p}
	}
	var partes []string
	for _, trecho := range strings.FieldsFunc(p, func(r rune) bool { return !unicode.IsLetter(r) && r != '_' }) {
		// 1e5DELETE e 0xDELETE: tira o expoente/prefixo hex que gruda na frente.
		partes = append(partes, trecho, strings.TrimLeft(trecho, "EX"))
	}
	return partes
}

// palavrasDoCodigo devolve as palavras fora de comentario, string e
// identificador delimitado — o que o servidor de fato interpreta como comando.
func palavrasDoCodigo(query string) []string {
	return tokensDoCodigo(query, soPalavras)
}

type modoToken int

const (
	soPalavras modoToken = iota
	// comPontuacao devolve tambem "(", ")" e ";" como tokens soltos.
	comPontuacao
	// comNomes e comPontuacao com nome inteiro num token so ([dbo].tblX), para
	// mostrar ao usuario; nao serve para a guarda, que olha cada parte.
	comNomes
)

func tokensDoCodigo(query string, modo modoToken) []string {
	var (
		palavras []string
		atual    strings.Builder
		r        = []rune(query)
	)
	fechar := func() {
		if atual.Len() > 0 {
			palavras = append(palavras, atual.String())
			atual.Reset()
		}
	}

	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '-' && proximo(r, i) == '-':
			fechar()
			i = pularAte(r, i, "\n")
		case c == '/' && proximo(r, i) == '*':
			fechar()
			i = pularComentarioBloco(r, i)
		case c == '\'':
			fechar()
			i = pularDelimitado(r, i, '\'')
		case c == '"':
			fechar()
			i = pularDelimitado(r, i, '"')
		case c == '[' && modo == comNomes:
			fim := pularDelimitado(r, i, ']')
			atual.WriteString(string(r[i:min(fim+1, len(r))]))
			i = fim
		case c == '[':
			fechar()
			i = pularDelimitado(r, i, ']')
		case unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("_@#$", c), c == '.' && modo == comNomes:
			atual.WriteRune(c)
		case modo != soPalavras && strings.ContainsRune("();", c):
			fechar()
			palavras = append(palavras, string(c))
		default:
			fechar()
		}
	}
	fechar()
	return palavras
}

func proximo(r []rune, i int) rune {
	if i+1 < len(r) {
		return r[i+1]
	}
	return 0
}

// pularAte devolve o indice do fim do trecho que termina em fim (ou do texto).
func pularAte(r []rune, i int, fim string) int {
	resto := string(r[i:])
	idx := strings.Index(resto, fim)
	if idx < 0 {
		return len(r)
	}
	return i + len([]rune(resto[:idx]))
}

// pularComentarioBloco trata /* */ aninhado, como o T-SQL aceita.
func pularComentarioBloco(r []rune, i int) int {
	nivel := 0
	for ; i < len(r); i++ {
		switch {
		case r[i] == '/' && proximo(r, i) == '*':
			nivel++
			i++
		case r[i] == '*' && proximo(r, i) == '/':
			nivel--
			i++
			if nivel == 0 {
				return i
			}
		}
	}
	return len(r)
}

// pularDelimitado anda ate o fechamento; fechamento repetido (duas aspas, ]]) e
// escape e nao encerra o trecho.
func pularDelimitado(r []rune, i int, fecha rune) int {
	for i++; i < len(r); i++ {
		if r[i] != fecha {
			continue
		}
		if proximo(r, i) == fecha {
			i++
			continue
		}
		return i
	}
	return len(r)
}
