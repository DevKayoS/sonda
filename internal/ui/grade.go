package ui

import (
	"strconv"
	"strings"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/mattn/go-runewidth"
)

const (
	larguraMaxColuna = 40
	larguraMinColuna = 4
	separadorColuna  = " │ "
)

// grade e a tabela de resultado com cursor de celula e rolagem nos dois eixos.
// Os metodos devolvem copia: o modelo troca a grade inteira a cada tecla.
type grade struct {
	conj     banco.Conjunto
	larguras []int
	linha    int // cursor
	coluna   int
	topo     int // primeira linha visivel
	esquerda int // primeira coluna visivel
}

func novaGrade(conj banco.Conjunto) grade {
	larguras := make([]int, len(conj.Colunas))
	for i, nome := range conj.Colunas {
		larguras[i] = runewidth.StringWidth(nome)
	}
	for _, linha := range conj.Linhas {
		for i, c := range linha {
			if w := runewidth.StringWidth(textoDeGrade(c.Texto)); w > larguras[i] {
				larguras[i] = w
			}
		}
	}
	for i, w := range larguras {
		larguras[i] = min(max(w, larguraMinColuna), larguraMaxColuna)
	}
	return grade{conj: conj, larguras: larguras}
}

// textoDeGrade e o que a celula mostra na grade: JSON compactado e o resto
// numa linha so.
func textoDeGrade(s string) string {
	return textoDeCelula(compactarJSON(s))
}

// textoDeCelula achata quebra de linha e tab para a celula caber numa linha.
func textoDeCelula(s string) string {
	return limparControle(strings.NewReplacer("\r\n", "↵", "\n", "↵", "\r", "↵", "\t", " ").Replace(s))
}

// limparControle tira caractere de controle vindo do banco: um ESC num
// nvarchar mexeria no terminal (cursor, OSC 52). Mantem so quebra de linha.
func limparControle(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return '�'
		}
		return r
	}, s)
}

func (g grade) vazia() bool { return len(g.conj.Colunas) == 0 }

// celulaAtual devolve a coluna e o valor completo sob o cursor.
func (g grade) celulaAtual() (string, banco.Celula, bool) {
	if g.vazia() || len(g.conj.Linhas) == 0 {
		return "", banco.Celula{}, false
	}
	return g.conj.Colunas[g.coluna], g.conj.Linhas[g.linha][g.coluna], true
}

// linhaAtualTSV serve para copiar a linha inteira e colar em planilha.
func (g grade) linhaAtualTSV() string {
	if g.vazia() || len(g.conj.Linhas) == 0 {
		return ""
	}
	partes := make([]string, len(g.conj.Colunas))
	for i, c := range g.conj.Linhas[g.linha] {
		if !c.Nulo {
			partes[i] = strings.ReplaceAll(c.Texto, "\t", " ")
		}
	}
	return strings.Join(partes, "\t")
}

// mover desloca o cursor e ajusta a rolagem para ele continuar visivel.
// linhasVisiveis e larguraUtil vem do tamanho do painel.
func (g grade) mover(dLinha, dColuna, linhasVisiveis, larguraUtil int) grade {
	if g.vazia() {
		return g
	}
	g.linha = limitar(g.linha+dLinha, 0, len(g.conj.Linhas)-1)
	g.coluna = limitar(g.coluna+dColuna, 0, len(g.conj.Colunas)-1)
	return g.ajustarRolagem(linhasVisiveis, larguraUtil)
}

func (g grade) ajustarRolagem(linhasVisiveis, larguraUtil int) grade {
	linhasVisiveis = max(linhasVisiveis, 1)
	if g.linha < g.topo {
		g.topo = g.linha
	}
	if g.linha >= g.topo+linhasVisiveis {
		g.topo = g.linha - linhasVisiveis + 1
	}
	if g.coluna < g.esquerda {
		g.esquerda = g.coluna
	}
	for g.esquerda < g.coluna && g.ultimaColunaVisivel(larguraUtil) < g.coluna {
		g.esquerda++
	}
	return g
}

// larguraGutter e o espaco do numero da linha.
func (g grade) larguraGutter() int {
	return len(strconv.Itoa(len(g.conj.Linhas))) + 1
}

// ultimaColunaVisivel e o indice da ultima coluna que cabe inteira a partir
// de esquerda (a primeira sempre aparece, mesmo cortada).
func (g grade) ultimaColunaVisivel(larguraUtil int) int {
	usado := g.larguraGutter()
	ultima := g.esquerda
	for i := g.esquerda; i < len(g.larguras); i++ {
		w := g.larguras[i] + runewidth.StringWidth(separadorColuna)
		if i > g.esquerda && usado+w > larguraUtil {
			break
		}
		usado += w
		ultima = i
	}
	return ultima
}

// render desenha cabecalho, regua e as linhas visiveis.
func (g grade) render(larguraUtil, linhasVisiveis int) string {
	if g.vazia() {
		return estiloSuave.Render("(consulta sem colunas)")
	}
	fim := g.ultimaColunaVisivel(larguraUtil)
	gutter := g.larguraGutter()

	var b strings.Builder
	b.WriteString(g.renderCabecalho(fim, gutter))
	b.WriteString("\n")
	b.WriteString(g.renderRegua(fim, gutter))

	if len(g.conj.Linhas) == 0 {
		b.WriteString("\n")
		b.WriteString(estiloSuave.Render("(nenhuma linha)"))
		return b.String()
	}
	ate := min(g.topo+max(linhasVisiveis, 1), len(g.conj.Linhas))
	for i := g.topo; i < ate; i++ {
		b.WriteString("\n")
		b.WriteString(g.renderLinha(i, fim, gutter))
	}
	return b.String()
}

func (g grade) renderCabecalho(fim, gutter int) string {
	partes := []string{strings.Repeat(" ", gutter)}
	for i := g.esquerda; i <= fim; i++ {
		partes = append(partes, estiloCabeca.Render(ajustar(g.conj.Colunas[i], g.larguras[i])))
	}
	return juntarColunas(partes)
}

func (g grade) renderRegua(fim, gutter int) string {
	partes := []string{strings.Repeat("─", gutter)}
	for i := g.esquerda; i <= fim; i++ {
		partes = append(partes, strings.Repeat("─", g.larguras[i]))
	}
	return estiloFraco.Render(strings.Join(partes, "─┼─"))
}

func (g grade) renderLinha(i, fim, gutter int) string {
	numero := estiloSuave.Render(runewidth.FillLeft(strconv.Itoa(i+1), gutter))
	partes := []string{numero}
	for c := g.esquerda; c <= fim; c++ {
		cel := g.conj.Linhas[i][c]
		texto := ajustar(textoDeGrade(cel.Texto), g.larguras[c])
		switch {
		case i == g.linha && c == g.coluna:
			texto = estiloSelecao.Render(texto)
		case cel.Nulo:
			texto = estiloNulo.Render(texto)
		case i == g.linha:
			texto = estiloTexto.Bold(true).Render(texto)
		default:
			texto = estiloTexto.Render(texto)
		}
		partes = append(partes, texto)
	}
	return juntarColunas(partes)
}

func juntarColunas(partes []string) string {
	return strings.Join(partes, estiloFraco.Render(separadorColuna))
}

// ajustar corta com reticencias ou completa com espaco ate a largura exata.
func ajustar(s string, largura int) string {
	if runewidth.StringWidth(s) > largura {
		s = runewidth.Truncate(s, largura, "…")
	}
	return runewidth.FillRight(s, largura)
}

func limitar(v, minimo, maximo int) int {
	if maximo < minimo {
		return minimo
	}
	return min(max(v, minimo), maximo)
}
