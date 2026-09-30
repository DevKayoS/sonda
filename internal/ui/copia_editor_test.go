package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestConsultaParaCopiar(t *testing.T) {
	texto := "select 1\nfrom a\n\nselect 2"
	casos := []struct {
		nome      string
		linha     int
		tudo      bool
		esperado  string
		descricao string
	}{
		{"bloco do cursor", 0, false, "select 1\nfrom a", "bloco"},
		{"segundo bloco", 3, false, "select 2", "bloco"},
		{"linha em branco cai no editor inteiro", 2, false, texto, "consulta"},
		{"editor inteiro", 0, true, texto, "consulta"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, desc := consultaParaCopiar(texto, c.linha, c.tudo)
			if got != c.esperado || desc != c.descricao {
				t.Fatalf("got (%q, %q), want (%q, %q)", got, desc, c.esperado, c.descricao)
			}
		})
	}
}

func TestConsultaParaCopiarVazio(t *testing.T) {
	if got, _ := consultaParaCopiar("  \n ", 0, true); got != "" {
		t.Fatalf("editor vazio deveria dar vazio, veio %q", got)
	}
}

func TestCtrlYNoEditorVazioAvisa(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m, _ = m.trocarFoco(focoEditor)
	novo, cmd := m.teclaEditor(teclaCtrlY())
	if cmd != nil {
		t.Fatal("editor vazio nao deveria copiar nada")
	}
	if novo.(Modelo).aviso == "" {
		t.Fatal("esperava aviso de nada para copiar")
	}
}

func TestCtrlYNoEditorCopia(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m, _ = m.trocarFoco(focoEditor)
	m.editor.SetValue("select 1")
	if _, cmd := m.teclaEditor(teclaCtrlY()); cmd == nil {
		t.Fatal("esperava comando de copia")
	}
}

func teclaCtrlY() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyCtrlY} }
