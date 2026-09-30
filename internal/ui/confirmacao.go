package ui

import (
	"fmt"
	"strings"

	"github.com/DevKayoS/sonda/internal/banco"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// linhasPreviaConfirmacao e quanto da consulta aparece na caixa de confirmacao.
const linhasPreviaConfirmacao = 8

// pedidoEscrita e a escrita parada esperando o usuario confirmar.
type pedidoEscrita struct {
	query    string
	semWhere bool
}

func (m Modelo) pedirConfirmacao(query string) Modelo {
	m = m.fecharSugestoes()
	m.confirmacao = &pedidoEscrita{query: query, semWhere: banco.SemWhere(query)}
	return m
}

// teclaConfirmacao: so "s" roda. Enter nao confirma de proposito, para o F5 +
// enter no reflexo nao gravar nada; qualquer outra tecla alem de n/esc e ignorada.
func (m Modelo) teclaConfirmacao(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "s", "S":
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
	linhas = append(linhas, previaConsulta(m.confirmacao.query, util)...)
	if m.confirmacao.semWhere {
		linhas = append(linhas, "", estiloErro.Bold(true).Render("⚠ UPDATE/DELETE sem WHERE — vai pegar a tabela inteira"))
	}
	linhas = append(linhas, "",
		estiloTexto.Render("s")+estiloSuave.Render(" executa e faz commit · ")+
			estiloTexto.Render("n/esc")+estiloSuave.Render(" cancela"))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(corVermel).
		Padding(0, 1).
		Width(largura - 2).
		Render(strings.Join(linhas, "\n"))
}

func previaConsulta(query string, largura int) []string {
	todas := strings.Split(strings.TrimSpace(limparControle(strings.ReplaceAll(query, "\t", "    "))), "\n")
	var linhas []string
	for i, l := range todas {
		if i == linhasPreviaConfirmacao {
			linhas = append(linhas, estiloSuave.Render(fmt.Sprintf("… mais %d linhas", len(todas)-i)))
			break
		}
		linhas = append(linhas, estiloTexto.Render(truncarLinha(l, largura)))
	}
	return linhas
}
