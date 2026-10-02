package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// conteudoDetalhe devolve o valor da celula como vai aparecer no detalhe:
// JSON indentado (ehJSON=true) ou o texto cru com tab virando espaco.
func (m Modelo) conteudoDetalhe() (texto string, ehJSON bool) {
	_, cel, ok := m.grade.celulaAtual()
	if !ok {
		return "", false
	}
	if !cel.Nulo {
		if formatado, ok := formatarJSON(cel.Texto); ok {
			return formatado, true
		}
	}
	return strings.ReplaceAll(cel.Texto, "\t", "    "), false
}

// linhasDetalhe e o detalhe ja pintado e quebrado na largura do painel, uma
// entrada por linha de tela.
func (m Modelo) linhasDetalhe() []string {
	texto, ehJSON := m.conteudoDetalhe()
	_, cel, _ := m.grade.celulaAtual()
	estilo := estiloTexto
	if cel.Nulo {
		estilo = estiloNulo
	}
	limpo := limparControle(texto)
	if ehJSON {
		limpo = colorirJSON(limpo)
	}
	return strings.Split(estilo.Width(m.larguraDetalhe()).Render(limpo), "\n")
}

// larguraDetalhe e alturaDetalhe descontam borda, padding e titulo do painel.
func (m Modelo) larguraDetalhe() int { return max(m.largura-4, 1) }

func (m Modelo) alturaDetalhe() int { return max(m.medidas().alturaResultado-3, 1) }

func (m Modelo) rolagemMaxima() int {
	return max(len(m.linhasDetalhe())-m.alturaDetalhe(), 0)
}

func (m Modelo) viewDetalhe(focado bool) string {
	coluna, _, _ := m.grade.celulaAtual()
	_, ehJSON := m.conteudoDetalhe()
	linhas := m.linhasDetalhe()
	altura := m.alturaDetalhe()
	inicio := limitar(m.rolagemDetalhe, 0, max(len(linhas)-altura, 0))
	fim := min(inicio+altura, len(linhas))

	partes := []string{tituloPainel(fmt.Sprintf("%s · linha %d", coluna, m.grade.linha+1), focado)}
	if ehJSON {
		partes = append(partes, estiloAcento.Render("JSON"))
	}
	if len(linhas) > altura {
		partes = append(partes, estiloFraco.Render(fmt.Sprintf("%d-%d de %d", inicio+1, fim, len(linhas))))
	}
	return strings.Join(partes, "  ") + "\n" + strings.Join(linhas[inicio:fim], "\n")
}

// teclaDetalhe trata a rolagem; ok=false deixa a tecla seguir para a grade.
func (m Modelo) teclaDetalhe(msg tea.KeyMsg) (Modelo, bool) {
	passo := 0
	switch msg.String() {
	case "J":
		passo = 1
	case "K":
		passo = -1
	case "pgdown", "ctrl+d":
		passo = m.alturaDetalhe()
	case "pgup", "ctrl+u":
		passo = -m.alturaDetalhe()
	default:
		return m, false
	}
	m.rolagemDetalhe = limitar(m.rolagemDetalhe+passo, 0, m.rolagemMaxima())
	return m, true
}

// textoParaCopiar e o que o y copia: no detalhe de um JSON vai o texto
// formatado que esta na tela; fora dele, o valor cru do banco.
func (m Modelo) textoParaCopiar() string {
	_, cel, ok := m.grade.celulaAtual()
	if !ok {
		return ""
	}
	if m.detalhe {
		if texto, ehJSON := m.conteudoDetalhe(); ehJSON {
			return texto
		}
	}
	return cel.Texto
}
