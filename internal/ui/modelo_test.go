package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/DevKayoS/sonda/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type executorFalso struct {
	res       banco.Resultado
	err       error
	consultas []string
	escritas  []string
}

func (e *executorFalso) Escrever(_ context.Context, _ config.Conexao, q string) (banco.Resultado, error) {
	e.escritas = append(e.escritas, q)
	res := e.res
	res.Escrita = true
	return res, e.err
}

func (e *executorFalso) Rodar(_ context.Context, _ config.Conexao, q string) (banco.Resultado, error) {
	e.consultas = append(e.consultas, q)
	return e.res, e.err
}

func (e *executorFalso) Testar(context.Context, config.Conexao) error { return e.err }

func (e *executorFalso) CarregarSchema(context.Context, config.Conexao) (banco.Schema, error) {
	return banco.Schema{Tabelas: []banco.Tabela{
		{Schema: "dbo", Nome: "tblContrato", Colunas: []banco.Coluna{{Nome: "ConId", Tipo: "int"}, {Nome: "ConValor", Tipo: "decimal"}}},
		{Schema: "dbo", Nome: "tblCliente", Colunas: []banco.Coluna{{Nome: "CliId", Tipo: "int"}}},
	}}, e.err
}

func modeloTeste(t *testing.T, exec *executorFalso) Modelo {
	t.Helper()
	cfg := config.Config{LimiteLinhas: 100, Conexoes: []config.Conexao{
		{Servidor: "prod", Banco: "LampDB", Usuario: "leitura", Host: "h", Porta: 1433},
		{Servidor: "prod", Banco: "LampDB", Usuario: "app", Host: "h", Porta: 1433},
	}}
	m := NovoModelo(Opcoes{Executor: exec, Config: cfg, CaminhoHistorico: filepath.Join(t.TempDir(), "h.json")})
	novo, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return novo.(Modelo)
}

func tecla(t *testing.T, m Modelo, k string) (Modelo, tea.Cmd) {
	t.Helper()
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "f5":
		msg = tea.KeyMsg{Type: tea.KeyF5}
	case "ctrl+r":
		msg = tea.KeyMsg{Type: tea.KeyCtrlR}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	novo, cmd := m.Update(msg)
	return novo.(Modelo), cmd
}

// executarCmd roda o comando e entrega as mensagens de volta ao modelo,
// ignorando o tique do spinner (que so agenda outro tique).
func executarCmd(m Modelo, cmd tea.Cmd) Modelo {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if lote, ok := msg.(tea.BatchMsg); ok {
		for _, c := range lote {
			if c == nil {
				continue
			}
			interna := c()
			if _, tique := interna.(msgTique); tique {
				continue
			}
			m = executarCmd(m, func() tea.Msg { return interna })
		}
		return m
	}
	novo, _ := m.Update(msg)
	return novo.(Modelo)
}

func TestEscolherConexaoETestar(t *testing.T) {
	exec := &executorFalso{}
	m := modeloTeste(t, exec)
	m, _ = tecla(t, m, "j")
	m, cmd := tecla(t, m, "enter")
	if m.ativa != 1 || m.foco != focoEditor {
		t.Fatalf("ativa=%d foco=%d", m.ativa, m.foco)
	}
	m = executarCmd(m, cmd)
	if m.situacao["prod_LampDB(app)"] != conexaoOk {
		t.Fatalf("situacao = %v", m.situacao)
	}
	if !strings.Contains(ansi.Strip(m.View()), "prod_LampDB(app)") {
		t.Fatal("titulo sem a conexao ativa")
	}
}

func TestRodarMostraResultado(t *testing.T) {
	exec := &executorFalso{res: banco.Resultado{Conjuntos: []banco.Conjunto{
		{Colunas: []string{"ContratoId"}, Linhas: [][]banco.Celula{{{Texto: "2596404"}}}},
		{Colunas: []string{"outro"}, Linhas: [][]banco.Celula{{{Texto: "x"}}}},
	}}}
	m := modeloTeste(t, exec)
	m, _ = tecla(t, m, "enter")
	m.editor.SetValue("select ContratoId from tblContrato")
	m, cmd := tecla(t, m, "f5")
	if !m.rodando {
		t.Fatal("deveria estar rodando")
	}
	m = executarCmd(m, cmd)
	if m.rodando || m.resultado == nil {
		t.Fatalf("resultado nao chegou: rodando=%v erro=%q", m.rodando, m.erro)
	}
	tela := ansi.Strip(m.View())
	if !strings.Contains(tela, "2596404") || !strings.Contains(tela, "1/2") {
		t.Fatalf("tela sem resultado:\n%s", tela)
	}

	m, _ = tecla(t, m, "tab")
	m, _ = tecla(t, m, "]")
	if m.conjunto != 1 {
		t.Fatalf("] nao trocou de result set: %d", m.conjunto)
	}
}

func TestRodarBloqueiaDDLSemChamarBanco(t *testing.T) {
	exec := &executorFalso{}
	m := modeloTeste(t, exec)
	m.editor.SetValue("drop table tblContrato")
	m, _ = tecla(t, m, "f5")
	if len(exec.consultas)+len(exec.escritas) != 0 || !strings.Contains(m.erro, "DROP") || m.confirmacao != nil {
		t.Fatalf("consultas=%v escritas=%v erro=%q", exec.consultas, exec.escritas, m.erro)
	}
}

func TestCtrlRRodaSoOBloco(t *testing.T) {
	exec := &executorFalso{}
	m := modeloTeste(t, exec)
	m, _ = tecla(t, m, "enter")
	m.editor.SetValue("select 1\n\nselect 2\nfrom t")
	m, cmd := tecla(t, m, "ctrl+r")
	executarCmd(m, cmd)
	if len(exec.consultas) != 1 || exec.consultas[0] != "select 2\nfrom t" {
		t.Fatalf("consultas = %q", exec.consultas)
	}
}

func TestErroDoBancoAparece(t *testing.T) {
	exec := &executorFalso{err: errors.New("Invalid object name 'tblX'")}
	m := modeloTeste(t, exec)
	m.editor.SetValue("select * from tblX")
	m, cmd := tecla(t, m, "f5")
	m = executarCmd(m, cmd)
	if !strings.Contains(ansi.Strip(m.View()), "Invalid object name") {
		t.Fatal("erro nao apareceu na tela")
	}
}

func TestResultadoAtrasadoEDescartado(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m.seq = 5
	m.rodando = true
	novo, _ := m.Update(msgResultado{seq: 4, err: errors.New("velho")})
	if got := novo.(Modelo); got.erro != "" || !got.rodando {
		t.Fatal("resposta de consulta antiga nao pode sobrescrever a atual")
	}
}

func TestHistorico(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	for _, q := range []string{"select 1", "select 2"} {
		m.editor.SetValue(q)
		var cmd tea.Cmd
		m, cmd = tecla(t, m, "f5")
		m = executarCmd(m, cmd)
	}
	m.editor.SetValue("rascunho")
	m = m.navegarHistorico(1)
	if m.editor.Value() != "select 2" {
		t.Fatalf("historico 1 = %q", m.editor.Value())
	}
	m = m.navegarHistorico(1).navegarHistorico(1)
	if m.editor.Value() != "select 1" {
		t.Fatalf("historico no limite = %q", m.editor.Value())
	}
	m = m.navegarHistorico(-1).navegarHistorico(-1)
	if m.editor.Value() != "rascunho" {
		t.Fatalf("rascunho perdido: %q", m.editor.Value())
	}

	recarregado, err := carregarHistorico(m.hist.caminho)
	if err != nil || len(recarregado.consultas) != 2 {
		t.Fatalf("historico nao persistiu: %v %v", recarregado.consultas, err)
	}
}

func TestBlocoNaLinha(t *testing.T) {
	texto := "select 1\n\nselect 2\nfrom t\n\n"
	casos := map[int]string{0: "select 1", 1: "", 2: "select 2\nfrom t", 3: "select 2\nfrom t", 99: ""}
	for linha, esperado := range casos {
		if got := blocoNaLinha(texto, linha); got != esperado {
			t.Errorf("linha %d: %q, esperado %q", linha, got, esperado)
		}
	}
}

func TestViewCabeNaTela(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	for i, linha := range strings.Split(m.View(), "\n") {
		if w := ansi.StringWidth(linha); w > 120 {
			t.Fatalf("linha %d com %d colunas", i, w)
		}
	}
	if n := len(strings.Split(m.View(), "\n")); n > 40 {
		t.Fatalf("view com %d linhas em terminal de 40", n)
	}
}

func TestNaoTrocaConexaoRodando(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m.rodando = true
	m, _ = tecla(t, m, "j")
	m, _ = tecla(t, m, "enter")
	if m.ativa != 0 || m.aviso == "" {
		t.Fatalf("trocou de conexao no meio da consulta: ativa=%d", m.ativa)
	}
}

func TestCtrlPNavegaHistorico(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m.editor.SetValue("select 1")
	m, cmd := tecla(t, m, "f5")
	m = executarCmd(m, cmd)
	m, _ = tecla(t, m, "enter") // foco no editor
	m.editor.SetValue("")
	novo, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	m = novo.(Modelo)
	if m.editor.Value() != "select 1" {
		t.Fatalf("ctrl+p nao trouxe o historico: %q", m.editor.Value())
	}
	novo, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if got := novo.(Modelo).editor.Value(); got != "" {
		t.Fatalf("ctrl+n nao voltou ao rascunho: %q", got)
	}
}

func digitar(t *testing.T, m Modelo, texto string) Modelo {
	t.Helper()
	for _, r := range texto {
		var msg tea.KeyMsg
		if r == ' ' {
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		} else {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		}
		novo, _ := m.Update(msg)
		m = novo.(Modelo)
	}
	return m
}

func TestAutocomplete(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m, cmd := tecla(t, m, "enter")
	m = executarCmd(m, cmd)
	if m.estadoSchema["prod_LampDB(leitura)"] != schemaPronto {
		t.Fatalf("schema nao carregou: %v", m.estadoSchema)
	}

	m = digitar(t, m, "select * from tblCo")
	if !m.sugestoesAbertas() || m.sug.Sugestoes[0].Texto != "tblContrato" {
		t.Fatalf("sugestoes = %+v", m.sug)
	}
	if !strings.Contains(ansi.Strip(m.View()), "tblContrato") {
		t.Fatal("caixa de sugestao nao desenhada")
	}
	m, _ = tecla(t, m, "tab")
	if m.editor.Value() != "select * from tblContrato" || m.sugestoesAbertas() || m.foco != focoEditor {
		t.Fatalf("tab nao completou: %q foco=%d", m.editor.Value(), m.foco)
	}

	m = digitar(t, m, " c where c.")
	if !m.sugestoesAbertas() || m.sug.Sugestoes[0].Texto != "ConId" {
		t.Fatalf("colunas do alias: %+v", m.sug)
	}
	novo, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = novo.(Modelo)
	m, _ = tecla(t, m, "tab")
	if !strings.HasSuffix(m.editor.Value(), "c.ConValor") {
		t.Fatalf("seta+tab: %q", m.editor.Value())
	}

	m = digitar(t, m, " and tb")
	m, _ = tecla(t, m, "esc")
	if m.sugestoesAbertas() {
		t.Fatal("esc nao fechou")
	}
	m, _ = tecla(t, m, "tab")
	if m.foco != focoResultado {
		t.Fatal("tab com lista fechada deveria trocar de painel")
	}
}

func TestAutocompleteSemSchemaNaoAbre(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m, _ = m.trocarFoco(focoEditor)
	m = digitar(t, m, "select * from tblCo")
	if m.sugestoesAbertas() {
		t.Fatal("sem schema nao deveria abrir")
	}
}

func TestSobrepor(t *testing.T) {
	got := sobrepor("abcdef\nghijkl", "XY", 2, 1)
	if ansi.Strip(got) != "abcdef\nghXYkl" {
		t.Fatalf("sobrepor = %q", ansi.Strip(got))
	}
}
