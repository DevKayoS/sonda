// Package banco executa as consultas da sonda no SQL Server.
package banco

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// palavrasProibidas sao os comandos que escrevem, mudam schema, chamam codigo
// arbitrario ou saem do servidor. A sonda e para validar com SELECT: qualquer
// uma delas fora de comentario, string ou identificador entre colchetes barra
// a consulta antes de ir para o banco.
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
		case c == '[':
			fechar()
			i = pularDelimitado(r, i, ']')
		case unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("_@#$", c):
			atual.WriteRune(c)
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
