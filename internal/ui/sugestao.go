package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/DevKayoS/sonda/internal/completar"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

const (
	sugestoesVisiveis   = 8
	larguraMaxSugestao  = 40
	larguraMaxDetalhe   = 28
	larguraGutterEditor = 3 // " 1 " do textarea com MaxHeight 0
)

type estadoSchema int

const (
	schemaAusente estadoSchema = iota
	schemaCarregando
	schemaPronto
	schemaFalhou
)

type msgSchema struct {
	rotulo string
	schema banco.Schema
	err    error
}

// carregarSchema busca as colunas da conexao em segundo plano. Sem forcar,
// aproveita o que ja foi carregado nesta sessao.
func (m Modelo) carregarSchema(i int, forcar bool) (Modelo, tea.Cmd) {
	c := m.conexoes[i]
	estado := m.estadoSchema[c.Rotulo()]
	if estado == schemaCarregando || (estado == schemaPronto && !forcar) {
		return m, nil
	}
	m.estadoSchema = copiarMapa(m.estadoSchema)
	m.estadoSchema[c.Rotulo()] = schemaCarregando
	exec := m.exec
	return m, func() tea.Msg {
		s, err := exec.CarregarSchema(context.Background(), c)
		return msgSchema{rotulo: c.Rotulo(), schema: s, err: err}
	}
}

func (m Modelo) receberSchema(msg msgSchema) Modelo {
	m.estadoSchema = copiarMapa(m.estadoSchema)
	if msg.err != nil {
		m.estadoSchema[msg.rotulo] = schemaFalhou
		m.aviso = "autocomplete sem schema: " + msg.err.Error()
		return m
	}
	m.estadoSchema[msg.rotulo] = schemaPronto
	m.indices = copiarMapa(m.indices)
	m.indices[msg.rotulo] = completar.NovoIndice(msg.schema)
	return m
}

func copiarMapa[K comparable, V any](orig map[K]V) map[K]V {
	novo := make(map[K]V, len(orig)+1)
	for k, v := range orig {
		novo[k] = v
	}
	return novo
}

// cursorNoTexto e a posicao do cursor em runas desde o inicio do editor.
func (m Modelo) cursorNoTexto() int {
	linhas := strings.Split(m.editor.Value(), "\n")
	pos := 0
	for i := 0; i < m.editor.Line() && i < len(linhas); i++ {
		pos += len([]rune(linhas[i])) + 1
	}
	info := m.editor.LineInfo()
	return pos + info.StartColumn + info.ColumnOffset
}

// atualizarSugestoes recalcula a lista para o texto atual; sem schema, fecha.
func (m Modelo) atualizarSugestoes(forcar bool) Modelo {
	ix, ok := m.indices[m.conexaoAtiva().Rotulo()]
	if !ok {
		m.sug = completar.Pedido{}
		if forcar {
			m.aviso = "schema ainda nao carregou para esta conexao"
		}
		return m
	}
	m.sug = ix.Sugerir(m.editor.Value(), m.cursorNoTexto(), forcar)
	m.sugSel = 0
	return m
}

func (m Modelo) fecharSugestoes() Modelo {
	m.sug = completar.Pedido{}
	return m
}

func (m Modelo) sugestoesAbertas() bool {
	return m.foco == focoEditor && len(m.sug.Sugestoes) > 0
}

// teclaSugestao trata as teclas que mexem na lista aberta. ok=false devolve a
// tecla para o fluxo normal.
func (m Modelo) teclaSugestao(msg tea.KeyMsg) (Modelo, bool) {
	n := len(m.sug.Sugestoes)
	switch msg.String() {
	case "tab":
		return m.aceitarSugestao(), true
	case "down", "ctrl+n":
		m.sugSel = (m.sugSel + 1) % n
		return m, true
	case "up", "ctrl+p":
		m.sugSel = (m.sugSel - 1 + n) % n
		return m, true
	case "esc":
		return m.fecharSugestoes(), true
	}
	return m, false
}

// aceitarSugestao troca o prefixo digitado pelo texto escolhido.
func (m Modelo) aceitarSugestao() Modelo {
	escolhida := m.sug.Sugestoes[m.sugSel]
	for range []rune(m.sug.Prefixo) {
		m.editor, _ = m.editor.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	texto := escolhida.Texto
	if escolhida.Tipo == completar.TipoColuna && precisaColchete(texto) {
		texto = "[" + texto + "]"
	}
	m.editor.InsertString(texto)
	return m.fecharSugestoes()
}

func precisaColchete(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return !(r == '_' || r == '@' || r == '#' || r == '$' ||
			('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') || r > 127)
	})
}

// caixaSugestoes desenha a lista com a janela de rolagem em volta da escolhida.
func (m Modelo) caixaSugestoes() string {
	sugs := m.sug.Sugestoes
	inicio := limitar(m.sugSel-sugestoesVisiveis+1, 0, max(len(sugs)-sugestoesVisiveis, 0))
	fim := min(inicio+sugestoesVisiveis, len(sugs))

	largTexto, largDetalhe := 0, 0
	for _, s := range sugs[inicio:fim] {
		largTexto = max(largTexto, runewidth.StringWidth(s.Texto))
		largDetalhe = max(largDetalhe, runewidth.StringWidth(s.Detalhe))
	}
	largTexto = min(largTexto, larguraMaxSugestao)
	largDetalhe = min(largDetalhe, larguraMaxDetalhe)

	linhas := make([]string, 0, fim-inicio+1)
	for i := inicio; i < fim; i++ {
		texto := ajustar(sugs[i].Texto, largTexto)
		detalhe := ajustar(sugs[i].Detalhe, largDetalhe)
		if i == m.sugSel {
			linhas = append(linhas, estiloSelecao.Render(" "+texto+"  "+detalhe+" "))
			continue
		}
		linhas = append(linhas, " "+corDoTipo(sugs[i].Tipo).Render(texto)+"  "+estiloSuave.Render(detalhe)+" ")
	}
	if len(sugs) > sugestoesVisiveis {
		linhas = append(linhas, estiloFraco.Render(fmt.Sprintf(" %d/%d · tab completa · esc fecha", m.sugSel+1, len(sugs))))
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(corAcento).
		Render(strings.Join(linhas, "\n"))
}

func corDoTipo(t completar.Tipo) lipgloss.Style {
	switch t {
	case completar.TipoTabela:
		return lipgloss.NewStyle().Foreground(corCiano)
	case completar.TipoPalavra:
		return lipgloss.NewStyle().Foreground(corVioleta)
	default:
		return estiloTexto
	}
}

// posicaoSugestoes calcula onde a caixa aparece: logo abaixo do cursor, na
// coluna onde comeca a palavra. O textarea nao expoe a rolagem, entao a linha
// visual e estimada; se nao couber embaixo, sobe para cima do cursor.
func (m Modelo) posicaoSugestoes(alturaCaixa, larguraCaixa int) (x, y int) {
	med := m.medidas()
	info := m.editor.LineInfo()
	// a caixa tem borda + espaco antes do texto: recua 2 para alinhar com a palavra
	x = med.larguraLista + 1 + larguraGutterEditor + info.CharOffset - runewidth.StringWidth(m.sug.Prefixo) - 1
	x = limitar(x, 0, max(m.largura-larguraCaixa, 0))

	linhaVisual := info.RowOffset
	larguraTexto := max(m.editor.Width(), 1)
	for i, linha := range strings.Split(m.editor.Value(), "\n") {
		if i >= m.editor.Line() {
			break
		}
		linhaVisual += max(1, (runewidth.StringWidth(linha)+larguraTexto-1)/larguraTexto)
	}
	linhaVisual = min(linhaVisual, max(m.editor.Height()-1, 0))

	cursorY := 3 + linhaVisual // titulo da tela + borda + titulo do painel
	y = cursorY + 1
	if y+alturaCaixa > m.altura {
		y = max(cursorY-alturaCaixa, 0)
	}
	return x, y
}

// sobrepor desenha caixa por cima de base a partir de (x, y).
func sobrepor(base, caixa string, x, y int) string {
	linhas := strings.Split(base, "\n")
	for i, l := range strings.Split(caixa, "\n") {
		r := y + i
		if r < 0 || r >= len(linhas) {
			continue
		}
		fundo := linhas[r]
		esquerda := ansi.Truncate(fundo, x, "")
		if w := ansi.StringWidth(esquerda); w < x {
			esquerda += strings.Repeat(" ", x-w)
		}
		direita := ansi.TruncateLeft(fundo, x+ansi.StringWidth(l), "")
		linhas[r] = esquerda + "\x1b[0m" + l + "\x1b[0m" + direita
	}
	return strings.Join(linhas, "\n")
}

// textoSchema e o pedaco do titulo que diz se o autocomplete esta pronto.
func (m Modelo) textoSchema() string {
	rotulo := m.conexaoAtiva().Rotulo()
	switch m.estadoSchema[rotulo] {
	case schemaCarregando:
		return estiloAviso.Render("carregando schema…")
	case schemaPronto:
		return estiloSuave.Render(fmt.Sprintf("schema %d tabelas", m.indices[rotulo].TotalTabelas()))
	case schemaFalhou:
		return estiloErro.Render("schema falhou (r na lista tenta de novo)")
	default:
		return ""
	}
}
