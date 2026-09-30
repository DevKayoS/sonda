package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

var quadrosSpinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// medidas sao as dimensoes externas (com borda) de cada painel.
type medidas struct {
	larguraLista, larguraEditor int
	alturaTopo, alturaResultado int
}

func (m Modelo) medidas() medidas {
	maiorRotulo := 0
	for _, c := range m.conexoes {
		maiorRotulo = max(maiorRotulo, runewidth.StringWidth(c.Rotulo()))
	}
	lista := min(maiorRotulo+8, 44, m.largura/2)
	topo := limitar(m.altura/3, 7, 16)
	return medidas{
		larguraLista:    lista,
		larguraEditor:   max(m.largura-lista, 10),
		alturaTopo:      topo,
		alturaResultado: max(m.altura-topo-2, 5), // titulo + rodape
	}
}

// areaGrade e quantas linhas de dado e quantas colunas de texto cabem no
// painel de resultado: tira borda (2), padding (2), titulo, cabecalho e regua.
func (m Modelo) areaGrade() (linhas, largura int) {
	med := m.medidas()
	return max(med.alturaResultado-5, 1), max(m.largura-4, 10)
}

func (m Modelo) View() string {
	if m.largura == 0 {
		return ""
	}
	med := m.medidas()
	topo := lipgloss.JoinHorizontal(lipgloss.Top,
		m.viewConexoes(med.larguraLista, med.alturaTopo),
		m.viewEditor(med.larguraEditor, med.alturaTopo),
	)
	tela := lipgloss.JoinVertical(lipgloss.Left,
		m.viewTitulo(),
		topo,
		m.viewResultado(m.largura, med.alturaResultado),
		m.viewRodape(),
	)
	if m.sugestoesAbertas() {
		caixa := m.caixaSugestoes()
		x, y := m.posicaoSugestoes(lipgloss.Height(caixa), lipgloss.Width(caixa))
		tela = sobrepor(tela, caixa, x, y)
	}
	if m.confirmacao != nil {
		caixa := m.caixaConfirmacao()
		x := max((m.largura-lipgloss.Width(caixa))/2, 0)
		y := max((m.altura-lipgloss.Height(caixa))/2, 0)
		tela = sobrepor(tela, caixa, x, y)
	}
	return tela
}

func (m Modelo) viewTitulo() string {
	c := m.conexaoAtiva()
	partes := []string{
		" " + degrade("sonda", gradienteTituloInicio, gradienteTituloFim),
		estiloFraco.Render("·"),
		marcadorConexao(m.situacao[c.Rotulo()]),
		estiloAcento.Render(c.Rotulo()),
		estiloSuave.Render(fmt.Sprintf("%s:%d", c.Host, c.Porta)),
	}
	if schema := m.textoSchema(); schema != "" {
		partes = append(partes, estiloFraco.Render("·"), schema)
	}
	return strings.Join(partes, " ")
}

// painel aplica a moldura com tamanho externo exato.
func painel(conteudo string, largura, altura int, focado bool) string {
	return molduraPainel(focado).
		Width(max(largura-2, 1)).
		Height(max(altura-2, 1)).
		MaxHeight(altura).
		Render(conteudo)
}

func (m Modelo) viewConexoes(largura, altura int) string {
	focado := m.foco == focoConexoes
	visiveis := max(altura-3, 1)
	inicio := max(m.cursor-visiveis+1, 0)
	util := max(largura-4, 1)

	linhas := []string{tituloPainel(fmt.Sprintf("CONEXÕES %d", len(m.conexoes)), focado)}
	for i := inicio; i < min(inicio+visiveis, len(m.conexoes)); i++ {
		rotulo := m.conexoes[i].Rotulo()
		texto := ajustar(rotulo, max(util-2, 1))
		switch {
		case focado && i == m.cursor:
			texto = estiloSelecao.Render(texto)
		case i == m.ativa:
			texto = estiloAcento.Render(texto)
		default:
			texto = estiloTexto.Render(texto)
		}
		linhas = append(linhas, marcadorConexao(m.situacao[rotulo])+" "+texto)
	}
	return painel(strings.Join(linhas, "\n"), largura, altura, focado)
}

// marcadorConexao usa forma alem de cor, como a torre.
func marcadorConexao(s situacaoConexao) string {
	switch s {
	case conexaoOk:
		return lipgloss.NewStyle().Foreground(corVerde).Render("●")
	case conexaoFalhou:
		return estiloErro.Render("✖")
	case conexaoTestando:
		return estiloAviso.Render("◔")
	default:
		return estiloSuave.Render("○")
	}
}

func (m Modelo) viewEditor(largura, altura int) string {
	focado := m.foco == focoEditor
	titulo := tituloPainel("QUERY", focado)
	if m.posHist > 0 {
		titulo += estiloSuave.Render(fmt.Sprintf("  histórico %d/%d", m.posHist, len(m.hist.consultas)))
	}
	return painel(titulo+"\n"+m.editor.View(), largura, altura, focado)
}

func (m Modelo) viewResultado(largura, altura int) string {
	focado := m.foco == focoResultado
	util := max(largura-4, 1)
	var corpo string
	switch {
	case m.rodando:
		quadro := quadrosSpinner[m.quadro%len(quadrosSpinner)]
		corpo = tituloPainel("RESULTADO", focado) + "\n" +
			estiloAviso.Render(fmt.Sprintf("%s rodando %s — esc cancela", quadro, time.Since(m.inicio).Round(100*time.Millisecond)))
	case m.erro != "":
		corpo = tituloPainel("ERRO", focado) + "\n" + estiloErro.Width(util).Render(limparControle(m.erro))
	case m.resultado == nil:
		corpo = tituloPainel("RESULTADO", focado) + "\n" +
			estiloSuave.Render("F5 roda o editor inteiro · ctrl+r roda o bloco sob o cursor (separado por linha em branco)")
	case len(m.resultado.Conjuntos) == 0 && m.resultado.Escrita:
		corpo = tituloPainel("RESULTADO", focado) + "\n" + textoEscrita(*m.resultado) +
			estiloSuave.Render(fmt.Sprintf(" · %s · %s", m.origem, m.resultado.Duracao.Round(time.Millisecond)))
	case len(m.resultado.Conjuntos) == 0:
		corpo = tituloPainel("RESULTADO", focado) + "\n" +
			estiloSuave.Render(fmt.Sprintf("consulta sem result set · %s", m.resultado.Duracao.Round(time.Millisecond)))
	case m.detalhe:
		corpo = m.viewDetalhe(focado, util)
	default:
		linhas, larguraGrade := m.areaGrade()
		corpo = m.tituloResultado(focado) + "\n" + m.grade.render(larguraGrade, linhas)
	}
	return painel(corpo, largura, altura, focado)
}

func (m Modelo) tituloResultado(focado bool) string {
	conj := m.resultado.Conjuntos[m.conjunto]
	partes := []string{tituloPainel("RESULTADO", focado), estiloAcento.Render(m.origem)}
	if n := len(m.resultado.Conjuntos); n > 1 {
		partes = append(partes, estiloAcento.Render(fmt.Sprintf("%d/%d", m.conjunto+1, n)))
	}
	partes = append(partes, estiloSuave.Render(fmt.Sprintf("%d linhas · %d colunas · %s",
		len(conj.Linhas), len(conj.Colunas), m.resultado.Duracao.Round(time.Millisecond))))
	if conj.Truncado {
		partes = append(partes, estiloAviso.Render(fmt.Sprintf("parou no limite de %d linhas", m.limite)))
	}
	if m.resultado.Escrita {
		partes = append(partes, textoEscrita(*m.resultado))
	}
	if len(conj.Linhas) > 0 {
		partes = append(partes, estiloFraco.Render(fmt.Sprintf("[%d,%d]", m.grade.linha+1, m.grade.coluna+1)))
	}
	return strings.Join(partes, "  ")
}

// textoEscrita e o recibo do commit. A contagem so e exata sem result set:
// SET NOCOUNT ON zera e INSERT/UPDATE com OUTPUT nao entra.
func textoEscrita(r banco.Resultado) string {
	texto := fmt.Sprintf("commit feito · %d linhas afetadas", r.LinhasAfetadas)
	if r.LinhasAfetadas == 0 || len(r.Conjuntos) > 0 {
		texto = fmt.Sprintf("commit feito · %d linhas contadas (SET NOCOUNT e OUTPUT não entram)", r.LinhasAfetadas)
	}
	return lipgloss.NewStyle().Foreground(corVerde).Bold(true).Render(texto)
}

func (m Modelo) viewDetalhe(focado bool, util int) string {
	coluna, cel, _ := m.grade.celulaAtual()
	titulo := tituloPainel(fmt.Sprintf("%s · linha %d", coluna, m.grade.linha+1), focado)
	estilo := estiloTexto
	if cel.Nulo {
		estilo = estiloNulo
	}
	return titulo + "\n" + estilo.Width(util).Render(limparControle(strings.ReplaceAll(cel.Texto, "\t", "    ")))
}

func (m Modelo) viewRodape() string {
	if m.confirmacao != nil {
		return estiloRodape.Render(m.confirmacao.dica())
	}
	if m.aviso != "" {
		return estiloRodape.Render(estiloAviso.Render(truncarLinha(limparControle(m.aviso), m.largura-2)))
	}
	var dicas string
	switch m.foco {
	case focoConexoes:
		dicas = "j/k mover · enter usar · t testar · r recarrega schema · tab foco · q sai"
	case focoEditor:
		dicas = "F5 roda tudo · ctrl+r roda bloco · ctrl+y copia bloco · alt+y copia tudo · ctrl+espaço sugere · ctrl+p/n histórico · ctrl+l limpa · tab foco"
	default:
		dicas = "hjkl mover · enter detalhe · y célula · Y linha · c tudo (TSV) · [ ] result set · q sai"
	}
	return estiloRodape.Render(truncarLinha(dicas, m.largura-2))
}

func truncarLinha(s string, largura int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return runewidth.Truncate(s, max(largura, 1), "…")
}
