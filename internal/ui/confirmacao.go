package ui

import (
	"fmt"
	"strings"

	"github.com/DevKayoS/sonda/internal/banco"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// linhasFixasConfirmacao sao as linhas da caixa que nao sao a consulta
// (titulo, conexao, comandos, aviso, rodape, bordas e espacos).
const linhasFixasConfirmacao = 14

// pedidoEscrita e a escrita parada esperando o usuario confirmar.
type pedidoEscrita struct {
	query    string
	comandos []string
	semWhere bool
}

func (p pedidoEscrita) teclaQueConfirma() string {
	// Sem WHERE pede shift+s: um "s" solto digitado no editor nao apaga a tabela.
	if p.semWhere {
		return "S"
	}
	return "s"
}

func (m Modelo) pedirConfirmacao(query string) Modelo {
	m = m.fecharSugestoes()
	m.confirmacao = &pedidoEscrita{query: query, comandos: banco.Comandos(query), semWhere: banco.SemWhere(query)}
	return m
}

// teclaConfirmacao: so "s" (ou "S" quando falta WHERE) roda. Enter nao
// confirma de proposito, para o F5 + enter no reflexo nao gravar nada;
// qualquer outra tecla alem de n/esc e ignorada.
func (m Modelo) teclaConfirmacao(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case m.confirmacao.teclaQueConfirma():
		query := m.confirmacao.query
		m.confirmacao = nil
		return m.disparar(query, m.exec.Escrever)
	case "n", "N", "esc":
		m.confirmacao = nil
		m.aviso = "escrita cancelada, nada foi enviado ao banco"
	}
	return m, nil
}

func (m Modelo) caixaConfirmacao() string {
	c := m.conexaoAtiva()
	largura := limitar(m.largura-8, 30, 90)
	util := largura - 4

	linhas := []string{
		estiloErro.Bold(true).Render("TEM CERTEZA? ESSA CONSULTA ESCREVE NO BANCO"),
		"",
		estiloSuave.Render("conexão ") + estiloAcento.Render(c.Rotulo()) + estiloSuave.Render(fmt.Sprintf("  %s:%d", c.Host, c.Porta)),
		"",
	}
	linhas = append(linhas, previaConsulta(m.confirmacao.query, util, max(m.altura-linhasFixasConfirmacao, 3))...)
	linhas = append(linhas, "", estiloAviso.Width(util).Render(
		fmt.Sprintf("%d comando(s): %s", len(m.confirmacao.comandos), strings.Join(m.confirmacao.comandos, " · "))))
	if m.confirmacao.semWhere {
		linhas = append(linhas, "", estiloErro.Bold(true).Render("⚠ UPDATE/DELETE sem WHERE — vai pegar a tabela inteira"))
	}
	linhas = append(linhas, "", m.confirmacao.dica())

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(corVermel).
		Padding(0, 1).
		Width(largura - 2).
		Render(strings.Join(linhas, "\n"))
}

func (p pedidoEscrita) dica() string {
	return estiloTexto.Render(p.teclaQueConfirma()) + estiloSuave.Render(" executa e faz commit · ") +
		estiloTexto.Render("n/esc") + estiloSuave.Render(" cancela")
}

// previaConsulta quebra as linhas longas em vez de cortar, para nada depois da
// coluna 90 ficar escondido. O que nao cabe na altura aparece na lista de comandos.
func previaConsulta(query string, largura, maxLinhas int) []string {
	texto := strings.TrimSpace(limparControle(strings.ReplaceAll(query, "\t", "    ")))
	todas := strings.Split(estiloTexto.Width(largura).Render(texto), "\n")
	if len(todas) <= maxLinhas {
		return todas
	}
	resto := len(todas) - maxLinhas + 1
	return append(todas[:maxLinhas-1:maxLinhas-1], estiloSuave.Render(fmt.Sprintf("… mais %d linhas (os comandos estão listados abaixo)", resto)))
}
