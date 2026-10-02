package ui

import (
	"context"
	"time"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/DevKayoS/sonda/internal/completar"
	"github.com/DevKayoS/sonda/internal/config"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

// Executor e o que a tela precisa do banco; o teste troca por um falso.
type Executor interface {
	Rodar(ctx context.Context, c config.Conexao, query string) (banco.Resultado, error)
	Escrever(ctx context.Context, c config.Conexao, query string) (banco.Resultado, error)
	Testar(ctx context.Context, c config.Conexao) error
	CarregarSchema(ctx context.Context, c config.Conexao) (banco.Schema, error)
}

type foco int

const (
	focoConexoes foco = iota
	focoEditor
	focoResultado
	totalFocos
)

type situacaoConexao int

const (
	conexaoNaoTestada situacaoConexao = iota
	conexaoTestando
	conexaoOk
	conexaoFalhou
)

type (
	msgResultado struct {
		seq int
		res banco.Resultado
		err error
	}
	msgTeste struct {
		rotulo string
		err    error
	}
	msgTique struct{ seq int }
)

const intervaloTique = 100 * time.Millisecond

// Modelo e o estado inteiro da tela.
type Modelo struct {
	exec     Executor
	conexoes []config.Conexao
	situacao map[string]situacaoConexao
	limite   int

	foco     foco
	cursor   int // na lista de conexoes
	ativa    int // conexao usada nas consultas
	editor   textarea.Model
	hist     historico
	posHist  int // 0 = texto atual, 1 = ultima do historico...
	rascunho string

	rodando  bool
	seq      int
	cancelar context.CancelFunc
	inicio   time.Time
	quadro   int

	resultado *banco.Resultado
	origem    string // conexao que gerou o resultado na tela
	erro      string
	conjunto  int
	grade     grade
	detalhe   bool
	// rolagemDetalhe e a primeira linha visivel do detalhe; volta a 0 ao
	// abrir o detalhe ou trocar de celula.
	rolagemDetalhe int

	confirmacao *pedidoEscrita // escrita esperando o "s" do usuario

	estadoSchema map[string]estadoSchema
	indices      map[string]completar.Indice
	sug          completar.Pedido
	sugSel       int

	aviso   string
	largura int
	altura  int
}

// Opcoes junta o que o main entrega para a tela.
type Opcoes struct {
	Executor         Executor
	Config           config.Config
	CaminhoHistorico string
}

func NovoModelo(op Opcoes) Modelo {
	hist, errHist := carregarHistorico(op.CaminhoHistorico)
	m := Modelo{
		exec:     op.Executor,
		conexoes: op.Config.Conexoes,
		situacao: map[string]situacaoConexao{},
		limite:   op.Config.LimiteLinhas,
		editor:   novoEditor(),
		hist:     hist,

		estadoSchema: map[string]estadoSchema{},
		indices:      map[string]completar.Indice{},
	}
	if errHist != nil {
		m.aviso = errHist.Error()
	}
	return m
}

func novoEditor() textarea.Model {
	ed := textarea.New()
	ed.Placeholder = "select top 10 * from ..."
	ed.ShowLineNumbers = true
	ed.Prompt = ""
	ed.CharLimit = 0
	ed.MaxHeight = 0
	focado, desfocado := textarea.DefaultStyles()
	focado.CursorLine = focado.CursorLine.Background(corBorda)
	focado.LineNumber = estiloFraco
	focado.CursorLineNumber = estiloAcento
	focado.Text = estiloTexto
	focado.Placeholder = estiloSuave
	desfocado.LineNumber = estiloFraco
	desfocado.Text = estiloSuave
	desfocado.Placeholder = estiloFraco
	ed.FocusedStyle, ed.BlurredStyle = focado, desfocado
	ed.Blur()
	return ed
}

func (m Modelo) Init() tea.Cmd { return textarea.Blink }

func (m Modelo) conexaoAtiva() config.Conexao { return m.conexoes[m.ativa] }

// trocarFoco devolve o modelo com o foco novo e o editor ligado so quando e ele.
func (m Modelo) trocarFoco(f foco) (Modelo, tea.Cmd) {
	m = m.fecharSugestoes()
	m.foco = (f + totalFocos) % totalFocos
	if m.foco == focoEditor {
		return m, m.editor.Focus()
	}
	m.editor.Blur()
	return m, nil
}

// testar confere login da conexao sem travar a tela.
func (m Modelo) testar(i int) (Modelo, tea.Cmd) {
	c := m.conexoes[i]
	m.situacao = copiarMapa(m.situacao)
	m.situacao[c.Rotulo()] = conexaoTestando
	exec := m.exec
	return m, func() tea.Msg {
		return msgTeste{rotulo: c.Rotulo(), err: exec.Testar(context.Background(), c)}
	}
}

// rodar classifica a consulta: leitura vai direto, escrita para na
// confirmacao, o que e sempre bloqueado nem chega ao banco.
func (m Modelo) rodar(query string) (Modelo, tea.Cmd) {
	if m.rodando {
		return m, nil
	}
	tipo, err := banco.Classificar(query)
	if err != nil {
		m.erro, m.resultado = err.Error(), nil
		return m, nil
	}
	if tipo == banco.Escrita {
		return m.pedirConfirmacao(query), nil
	}
	return m.disparar(query, m.exec.Rodar)
}

type funcExecutar func(ctx context.Context, c config.Conexao, query string) (banco.Resultado, error)

// disparar roda em goroutine; seq descarta resposta de consulta cancelada que
// chegue depois de uma nova.
func (m Modelo) disparar(query string, executarNoBanco funcExecutar) (Modelo, tea.Cmd) {
	m.hist = m.hist.com(query)
	if err := m.hist.salvar(); err != nil {
		m.aviso = err.Error()
	}
	m.posHist = 0

	ctx, cancelar := context.WithCancel(context.Background())
	m.seq++
	m.rodando, m.cancelar, m.inicio, m.erro, m.detalhe = true, cancelar, time.Now(), "", false
	m.rolagemDetalhe = 0
	seq, c := m.seq, m.conexaoAtiva()
	m.origem = c.Rotulo()
	executar := func() tea.Msg {
		res, err := executarNoBanco(ctx, c, query)
		return msgResultado{seq: seq, res: res, err: err}
	}
	return m, tea.Batch(executar, tique(seq))
}

func tique(seq int) tea.Cmd {
	return tea.Tick(intervaloTique, func(time.Time) tea.Msg { return msgTique{seq: seq} })
}

func (m Modelo) receberResultado(msg msgResultado) Modelo {
	if msg.seq != m.seq {
		return m
	}
	if m.cancelar != nil {
		m.cancelar()
	}
	m.rodando, m.cancelar = false, nil
	if msg.err != nil {
		m.erro, m.resultado = msg.err.Error(), nil
		return m
	}
	res := msg.res
	m.resultado, m.conjunto, m.erro = &res, 0, ""
	return m.mostrarConjunto(0)
}

func (m Modelo) mostrarConjunto(i int) Modelo {
	if m.resultado == nil || len(m.resultado.Conjuntos) == 0 {
		m.grade = grade{}
		return m
	}
	m.conjunto = limitar(i, 0, len(m.resultado.Conjuntos)-1)
	m.grade = novaGrade(m.resultado.Conjuntos[m.conjunto])
	m.rolagemDetalhe = 0
	return m
}

// navegarHistorico troca o texto do editor pela consulta anterior/seguinte.
// O que estava digitado fica guardado e volta quando se desce ate o fim.
func (m Modelo) navegarHistorico(passo int) Modelo {
	m = m.fecharSugestoes()
	destino := m.posHist + passo
	if destino < 0 {
		return m
	}
	if destino == 0 {
		m.posHist = 0
		m.editor.SetValue(m.rascunho)
		return m
	}
	consulta, ok := m.hist.item(destino)
	if !ok {
		return m
	}
	if m.posHist == 0 {
		m.rascunho = m.editor.Value()
	}
	m.posHist = destino
	m.editor.SetValue(consulta)
	return m
}
