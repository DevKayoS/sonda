// Package completar decide o que sugerir no editor a partir do schema do banco
// e do texto em volta do cursor. Nao conhece a tela: recebe texto, devolve lista.
package completar

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/DevKayoS/sonda/internal/banco"
)

type Tipo int

const (
	TipoColuna Tipo = iota
	TipoTabela
	TipoPalavra
)

type Sugestao struct {
	Texto   string
	Detalhe string
	Tipo    Tipo
}

// Pedido e o resultado: Prefixo e o trecho ja digitado que a sugestao troca.
type Pedido struct {
	Prefixo   string
	Sugestoes []Sugestao
}

const (
	maxSugestoes   = 500
	minPrefixoAuto = 2
	schemaPadrao   = "dbo"
)

var palavrasChave = []string{
	"SELECT", "FROM", "WHERE", "AND", "OR", "NOT", "NULL", "IS", "IN", "LIKE", "BETWEEN",
	"JOIN", "INNER", "LEFT", "RIGHT", "OUTER", "CROSS", "APPLY", "ON", "AS",
	"ORDER BY", "GROUP BY", "HAVING", "TOP", "DISTINCT", "COUNT", "SUM", "MAX", "MIN", "AVG",
	"CASE", "WHEN", "THEN", "ELSE", "END", "EXISTS", "UNION", "WITH (NOLOCK)", "DESC", "ASC",
	"GETDATE()", "CAST", "CONVERT", "ISNULL", "COALESCE", "DATEADD", "DATEDIFF",
}

// palavras que, antes do cursor, pedem nome de tabela.
var pedemTabela = map[string]bool{"FROM": true, "JOIN": true, "APPLY": true, "INTO": true, "UPDATE": true}

// naoSaoAlias aparecem logo depois do nome da tabela sem ser apelido dela.
var naoSaoAlias = map[string]bool{
	"WHERE": true, "JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true,
	"CROSS": true, "OUTER": true, "ON": true, "WITH": true, "GROUP": true, "ORDER": true,
	"UNION": true, "HAVING": true, "AS": true, "APPLY": true, "OPTION": true,
}

var reTabelaUsada = regexp.MustCompile(`(?i)\b(?:from|join|apply)\s+((?:\[?[\w@#$]+\]?\.)?\[?[\w@#$]+\]?)(?:\s+(?:as\s+)?([\w@#$]+))?`)

// Indice e o schema organizado para busca sem distinguir maiuscula.
type Indice struct {
	tabelas []banco.Tabela
	porNome map[string]int // "tbl" e "schema.tbl", minusculos
	schemas map[string]bool
}

func NovoIndice(s banco.Schema) Indice {
	ix := Indice{tabelas: s.Tabelas, porNome: map[string]int{}, schemas: map[string]bool{}}
	for i, t := range s.Tabelas {
		nome := strings.ToLower(t.Nome)
		completo := strings.ToLower(t.Schema) + "." + nome
		ix.porNome[completo] = i
		// dbo ganha do resto quando o mesmo nome existe em dois schemas.
		if _, existe := ix.porNome[nome]; !existe || strings.EqualFold(t.Schema, schemaPadrao) {
			ix.porNome[nome] = i
		}
		ix.schemas[strings.ToLower(t.Schema)] = true
	}
	return ix
}

func (ix Indice) TotalTabelas() int { return len(ix.tabelas) }

// Sugerir olha o texto ate o cursor (em runas). forcar abre mesmo sem prefixo.
func (ix Indice) Sugerir(texto string, cursor int, forcar bool) Pedido {
	r := []rune(texto)
	cursor = min(max(cursor, 0), len(r))
	if dentroDeStringOuComentario(r[:cursor]) {
		return Pedido{}
	}

	inicioPrefixo := voltarPalavra(r, cursor)
	prefixo := string(r[inicioPrefixo:cursor])
	qualificador, inicioQualif := "", inicioPrefixo
	if inicioPrefixo > 0 && r[inicioPrefixo-1] == '.' {
		inicioQualif = voltarQualificador(r, inicioPrefixo-1)
		qualificador = strings.Trim(string(r[inicioQualif:inicioPrefixo-1]), "[]")
	}
	if !forcar && qualificador == "" && len([]rune(prefixo)) < minPrefixoAuto {
		return Pedido{}
	}

	paragrafo := paragrafoEm(r, cursor)
	var candidatos []Sugestao
	switch {
	case qualificador != "":
		candidatos = ix.depoisDoPonto(qualificador, paragrafo)
	case pedemTabela[palavraAnterior(r, inicioQualif)]:
		candidatos = ix.sugestoesDeTabela("")
	default:
		candidatos = ix.livre(paragrafo)
	}

	sugestoes := filtrar(candidatos, prefixo)
	if len(sugestoes) == 1 && strings.EqualFold(sugestoes[0].Texto, prefixo) {
		return Pedido{}
	}
	return Pedido{Prefixo: prefixo, Sugestoes: sugestoes}
}

// depoisDoPonto: alias ou tabela da as colunas; schema da as tabelas dele.
func (ix Indice) depoisDoPonto(qualificador, paragrafo string) []Sugestao {
	if i, ok := ix.resolver(qualificador, paragrafo); ok {
		return colunasDe(ix.tabelas[i])
	}
	if ix.schemas[strings.ToLower(qualificador)] {
		return ix.sugestoesDeTabela(qualificador)
	}
	return nil
}

// livre e o meio do SELECT/WHERE: colunas das tabelas ja citadas e palavras
// SQL; sem tabela citada ainda, nomes de tabela.
func (ix Indice) livre(paragrafo string) []Sugestao {
	var candidatos []Sugestao
	vistas := map[string]bool{}
	for _, i := range ix.tabelasUsadas(paragrafo) {
		for _, s := range colunasDe(ix.tabelas[i]) {
			if !vistas[strings.ToLower(s.Texto)] {
				vistas[strings.ToLower(s.Texto)] = true
				candidatos = append(candidatos, s)
			}
		}
	}
	if len(candidatos) == 0 {
		candidatos = ix.sugestoesDeTabela("")
	}
	for _, p := range palavrasChave {
		candidatos = append(candidatos, Sugestao{Texto: p, Detalhe: "sql", Tipo: TipoPalavra})
	}
	return candidatos
}

func colunasDe(t banco.Tabela) []Sugestao {
	out := make([]Sugestao, len(t.Colunas))
	for i, c := range t.Colunas {
		out[i] = Sugestao{Texto: c.Nome, Detalhe: t.Nome + " · " + c.Tipo, Tipo: TipoColuna}
	}
	return out
}

// sugestoesDeTabela lista tabelas; com schema, so as dele e sem prefixar.
func (ix Indice) sugestoesDeTabela(schema string) []Sugestao {
	var out []Sugestao
	for _, t := range ix.tabelas {
		if schema != "" && !strings.EqualFold(t.Schema, schema) {
			continue
		}
		texto := t.Nome
		if schema == "" && !strings.EqualFold(t.Schema, schemaPadrao) {
			texto = t.Schema + "." + t.Nome
		}
		out = append(out, Sugestao{Texto: texto, Detalhe: t.Schema, Tipo: TipoTabela})
	}
	return out
}

// resolver acha a tabela de um alias (`c` em `from tblContrato c`) ou pelo nome.
func (ix Indice) resolver(nome, paragrafo string) (int, bool) {
	for _, m := range reTabelaUsada.FindAllStringSubmatch(paragrafo, -1) {
		if alias := m[2]; alias != "" && strings.EqualFold(alias, nome) && !naoSaoAlias[strings.ToUpper(alias)] {
			if i, ok := ix.tabelaPorNome(m[1]); ok {
				return i, true
			}
		}
	}
	return ix.tabelaPorNome(nome)
}

func (ix Indice) tabelaPorNome(nome string) (int, bool) {
	nome = strings.ToLower(strings.NewReplacer("[", "", "]", "").Replace(nome))
	i, ok := ix.porNome[nome]
	return i, ok
}

func (ix Indice) tabelasUsadas(paragrafo string) []int {
	var out []int
	vistas := map[int]bool{}
	for _, m := range reTabelaUsada.FindAllStringSubmatch(paragrafo, -1) {
		if i, ok := ix.tabelaPorNome(m[1]); ok && !vistas[i] {
			vistas[i] = true
			out = append(out, i)
		}
	}
	return out
}

// filtrar: primeiro quem comeca com o prefixo, depois quem so contem.
func filtrar(candidatos []Sugestao, prefixo string) []Sugestao {
	p := strings.ToLower(prefixo)
	var comeca, contem []Sugestao
	for _, c := range candidatos {
		t := strings.ToLower(c.Texto)
		switch {
		case strings.HasPrefix(t, p):
			comeca = append(comeca, c)
		case p != "" && strings.Contains(t, p):
			contem = append(contem, c)
		}
	}
	if p != "" {
		ordenar(comeca)
		ordenar(contem)
	}
	out := append(comeca, contem...)
	if len(out) > maxSugestoes {
		out = out[:maxSugestoes]
	}
	return out
}

// ordenar poe coluna e tabela antes de palavra SQL e, entre nomes, o mais
// curto primeiro (o mais perto do que foi digitado). Palavra SQL fica na ordem
// da lista, que ja e por frequencia de uso.
func ordenar(s []Sugestao) {
	sort.SliceStable(s, func(i, j int) bool {
		if s[i].Tipo == TipoPalavra || s[j].Tipo == TipoPalavra {
			return s[i].Tipo != TipoPalavra && s[j].Tipo == TipoPalavra
		}
		return len(s[i].Texto) < len(s[j].Texto)
	})
}

func ehLetraDePalavra(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("_@#$", c)
}

func voltarPalavra(r []rune, i int) int {
	for i > 0 && ehLetraDePalavra(r[i-1]) {
		i--
	}
	return i
}

// voltarQualificador anda para tras de um `c`, `[dbo]` ou `tbl` antes do ponto.
func voltarQualificador(r []rune, i int) int {
	for i > 0 && (ehLetraDePalavra(r[i-1]) || r[i-1] == '[' || r[i-1] == ']') {
		i--
	}
	return i
}

// palavraAnterior e a palavra antes de i, pulando espaco. Em maiuscula.
func palavraAnterior(r []rune, i int) string {
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	fim := i
	return strings.ToUpper(string(r[voltarPalavra(r, fim):fim]))
}

// paragrafoEm e o trecho entre linhas em branco que contem o cursor, o mesmo
// bloco que o ctrl+r roda: alias de outra consulta do editor nao conta.
func paragrafoEm(r []rune, cursor int) string {
	linhas := strings.Split(string(r), "\n")
	linha := strings.Count(string(r[:cursor]), "\n")
	inicio, fim := linha, linha
	for inicio > 0 && strings.TrimSpace(linhas[inicio-1]) != "" {
		inicio--
	}
	for fim < len(linhas)-1 && strings.TrimSpace(linhas[fim+1]) != "" {
		fim++
	}
	return strings.Join(linhas[inicio:fim+1], "\n")
}

// dentroDeStringOuComentario: nao sugere nada dentro de 'texto' ou -- nota.
func dentroDeStringOuComentario(r []rune) bool {
	linha := string(r[strings.LastIndex(string(r), "\n")+1:])
	aspas := strings.Count(linha, "'")
	if aspas%2 == 1 {
		return true
	}
	return strings.Contains(stripStrings(linha), "--")
}

func stripStrings(s string) string {
	var b strings.Builder
	dentro := false
	for _, c := range s {
		if c == '\'' {
			dentro = !dentro
			continue
		}
		if !dentro {
			b.WriteRune(c)
		}
	}
	return b.String()
}
