package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Modelo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.largura, m.altura = msg.Width, msg.Height
		return m.redimensionar(), nil

	case msgResultado:
		return m.receberResultado(msg), nil

	case msgTeste:
		m.situacao = copiarMapa(m.situacao)
		if msg.err != nil {
			m.situacao[msg.rotulo] = conexaoFalhou
			m.aviso = msg.err.Error()
		} else {
			m.situacao[msg.rotulo] = conexaoOk
		}
		return m, nil

	case msgTique:
		if !m.rodando || msg.seq != m.seq {
			return m, nil
		}
		m.quadro++
		return m, tique(msg.seq)

	case msgSchema:
		return m.receberSchema(msg), nil

	case msgCopiado:
		if msg.err != nil {
			m.aviso = "copiar falhou: " + msg.err.Error()
		} else {
			m.aviso = msg.descricao + " copiado"
		}
		return m, nil

	case tea.KeyMsg:
		return m.tecla(msg)
	}

	if m.foco == focoEditor {
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Modelo) tecla(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.aviso = ""
	if m.confirmacao != nil && msg.String() != "ctrl+c" {
		return m.teclaConfirmacao(msg)
	}
	if m.sugestoesAbertas() {
		if novo, ok := m.teclaSugestao(msg); ok {
			return novo, nil
		}
	}
	switch msg.String() {
	case "ctrl+c":
		if m.cancelar != nil {
			m.cancelar()
		}
		return m, tea.Quit
	case "esc":
		if m.rodando {
			m.cancelar()
			return m, nil
		}
		if m.detalhe {
			m.detalhe = false
			return m, nil
		}
	case "f5":
		return m.rodar(m.editor.Value())
	case "ctrl+r":
		return m.rodar(blocoNaLinha(m.editor.Value(), m.editor.Line()))
	case "tab":
		return m.trocarFoco(m.foco + 1)
	case "shift+tab":
		return m.trocarFoco(m.foco - 1)
	}

	switch m.foco {
	case focoConexoes:
		return m.teclaConexoes(msg)
	case focoEditor:
		return m.teclaEditor(msg)
	default:
		return m.teclaResultado(msg)
	}
}

func (m Modelo) teclaConexoes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.cursor = limitar(m.cursor-1, 0, len(m.conexoes)-1)
	case "down", "j":
		m.cursor = limitar(m.cursor+1, 0, len(m.conexoes)-1)
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(m.conexoes) - 1
	case "t":
		return m.testar(m.cursor)
	case "r":
		return m.carregarSchema(m.cursor, true)
	case "enter", " ":
		if m.rodando {
			m.aviso = "consulta rodando — esc cancela antes de trocar de conexao"
			return m, nil
		}
		m.ativa = m.cursor
		m, cmdTeste := m.testar(m.cursor)
		m, cmdSchema := m.carregarSchema(m.cursor, false)
		m, cmdFoco := m.trocarFoco(focoEditor)
		return m, tea.Batch(cmdTeste, cmdSchema, cmdFoco)
	}
	return m, nil
}

func (m Modelo) teclaEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+p", "ctrl+up":
		return m.navegarHistorico(1), nil
	case "ctrl+n", "ctrl+down":
		return m.navegarHistorico(-1), nil
	case "ctrl+l":
		m.editor.Reset()
		return m.fecharSugestoes(), nil
	case "ctrl+@", "ctrl+ ":
		return m.atualizarSugestoes(true), nil
	case "ctrl+y":
		return m.copiarConsulta(false)
	case "alt+y":
		return m.copiarConsulta(true)
	}
	var cmd tea.Cmd
	m.editor, cmd = m.editor.Update(msg)
	// So digitar reabre a lista; andar com o cursor fecha.
	if msg.Type == tea.KeyRunes || msg.Type == tea.KeyBackspace || msg.Type == tea.KeySpace {
		return m.atualizarSugestoes(false), cmd
	}
	return m.fecharSugestoes(), cmd
}

func (m Modelo) teclaResultado(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	linhas, largura := m.areaGrade()
	if m.detalhe {
		if novo, ok := m.teclaDetalhe(msg); ok {
			return novo, nil
		}
	}
	mover := func(dl, dc int) (tea.Model, tea.Cmd) {
		m.grade = m.grade.mover(dl, dc, linhas, largura)
		m.rolagemDetalhe = 0
		return m, nil
	}
	total := len(m.grade.conj.Linhas) + len(m.grade.conj.Colunas)

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		return mover(-1, 0)
	case "down", "j":
		return mover(1, 0)
	case "left", "h":
		return mover(0, -1)
	case "right", "l":
		return mover(0, 1)
	case "pgup", "ctrl+u":
		return mover(-linhas, 0)
	case "pgdown", "ctrl+d":
		return mover(linhas, 0)
	case "g", "home":
		return mover(-total, 0)
	case "G", "end":
		return mover(total, 0)
	case "0", "^":
		return mover(0, -total)
	case "$":
		return mover(0, total)
	case "]":
		return m.mostrarConjunto(m.conjunto + 1), nil
	case "[":
		return m.mostrarConjunto(m.conjunto - 1), nil
	case "enter":
		if _, _, ok := m.grade.celulaAtual(); ok {
			m.detalhe = !m.detalhe
			m.rolagemDetalhe = 0
		}
		return m, nil
	case "y":
		if _, _, ok := m.grade.celulaAtual(); ok {
			return m, copiar(m.textoParaCopiar(), "celula")
		}
	case "Y":
		if tsv := m.grade.linhaAtualTSV(); tsv != "" {
			return m, copiar(tsv, fmt.Sprintf("linha %d", m.grade.linha+1))
		}
	case "c":
		if m.resultado != nil {
			return m, copiar(conjuntoTSV(m.grade), "resultado")
		}
	}
	return m, nil
}

// copiarConsulta copia o bloco do cursor (ou o editor inteiro) sem os numeros
// de linha e bordas que viriam junto selecionando com o mouse.
func (m Modelo) copiarConsulta(tudo bool) (tea.Model, tea.Cmd) {
	texto, descricao := consultaParaCopiar(m.editor.Value(), m.editor.Line(), tudo)
	if texto == "" {
		m.aviso = "nada para copiar"
		return m.fecharSugestoes(), nil
	}
	return m.fecharSugestoes(), copiar(texto, descricao)
}

// conjuntoTSV copia cabecalho + todas as linhas, pronto para colar no Excel.
func conjuntoTSV(g grade) string {
	linhas := []string{strings.Join(g.conj.Colunas, "\t")}
	for i := range g.conj.Linhas {
		g.linha = i
		linhas = append(linhas, g.linhaAtualTSV())
	}
	return strings.Join(linhas, "\n")
}

// redimensionar ajusta o editor e reenquadra a grade ao tamanho novo.
func (m Modelo) redimensionar() Modelo {
	med := m.medidas()
	m.editor.SetWidth(max(med.larguraEditor-4, 10))
	m.editor.SetHeight(max(med.alturaTopo-3, 1))
	linhas, largura := m.areaGrade()
	m.grade = m.grade.ajustarRolagem(linhas, largura)
	return m
}
