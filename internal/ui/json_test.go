package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/charmbracelet/x/ansi"
)

func TestFormatarJSON(t *testing.T) {
	casos := []struct {
		nome, entrada, esperado string
		ok                      bool
	}{
		{"objeto", `{"a":1,"b":[true,null]}`, "{\n  \"a\": 1,\n  \"b\": [\n    true,\n    null\n  ]\n}", true},
		{"lista com espaco em volta", "  [1, 2]\n", "[\n  1,\n  2\n]", true},
		{"texto comum", "fulano de tal", "", false},
		{"numero solto nao conta", "42", "", false},
		{"string solta nao conta", `"oi"`, "", false},
		{"chave quebrada", `{"a":}`, "", false},
		{"vazio", "", "", false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			saida, ok := formatarJSON(c.entrada)
			if ok != c.ok || saida != c.esperado {
				t.Fatalf("formatarJSON(%q) = %q, %v; esperava %q, %v", c.entrada, saida, ok, c.esperado, c.ok)
			}
		})
	}
}

func TestCompactarJSON(t *testing.T) {
	if got := compactarJSON("{\n  \"a\": 1\n}"); got != `{"a":1}` {
		t.Fatalf("compactou errado: %q", got)
	}
	if got := compactarJSON("linha\ncom quebra"); got != "linha\ncom quebra" {
		t.Fatalf("texto comum nao devia mudar: %q", got)
	}
}

func TestColorirJSON_PreservaTexto(t *testing.T) {
	entrada := "{\n  \"nome\": \"a \\\"b\\\" c\",\n  \"n\": -1.5e3,\n  \"ok\": false\n}"
	if got := ansi.Strip(colorirJSON(entrada)); got != entrada {
		t.Fatalf("colorir mudou o texto:\n%s", got)
	}
}

func TestGrade_JSONComQuebraViraUmaLinha(t *testing.T) {
	g := novaGrade(conjuntoComTexto("{\n  \"a\": 1\n}"))
	saida := ansi.Strip(g.render(200, 10))
	if !strings.Contains(saida, `{"a":1}`) {
		t.Fatalf("esperava JSON compacto na grade:\n%s", saida)
	}
}

func conjuntoComTexto(texto string) banco.Conjunto {
	return banco.Conjunto{Colunas: []string{"payload"}, Linhas: [][]banco.Celula{{{Texto: texto}}}}
}

// jsonLongo tem uma chave por linha depois de indentado, mais do que cabe na tela.
func jsonLongo(n int) string {
	partes := make([]string, n)
	for i := range partes {
		partes[i] = fmt.Sprintf(`"k%02d":%d`, i, i)
	}
	return "{" + strings.Join(partes, ",") + "}"
}

func modeloComResultado(t *testing.T, conj banco.Conjunto) Modelo {
	t.Helper()
	m := modeloTeste(t, &executorFalso{res: banco.Resultado{Conjuntos: []banco.Conjunto{conj}}})
	m, _ = tecla(t, m, "enter")
	m.editor.SetValue("select payload from t")
	m, cmd := tecla(t, m, "f5")
	m = executarCmd(m, cmd)
	m, _ = tecla(t, m, "tab")
	return m
}

func TestDetalhe_JSONFormatadoERolagem(t *testing.T) {
	m := modeloComResultado(t, conjuntoComTexto(jsonLongo(60)))
	m, _ = tecla(t, m, "enter")

	tela := ansi.Strip(m.View())
	if !strings.Contains(tela, `"k00": 0,`) || !strings.Contains(tela, "JSON") {
		t.Fatalf("detalhe devia mostrar JSON indentado:\n%s", tela)
	}
	if strings.Contains(tela, `"k59": 59`) {
		t.Fatalf("o fim do JSON nao devia caber sem rolar:\n%s", tela)
	}

	for range 80 {
		m, _ = tecla(t, m, "J")
	}
	if tela = ansi.Strip(m.View()); !strings.Contains(tela, `"k59": 59`) {
		t.Fatalf("J devia rolar ate o fim:\n%s", tela)
	}
	if strings.Contains(tela, `"k00": 0,`) {
		t.Fatalf("rolou mas o topo continua na tela:\n%s", tela)
	}

	m, _ = tecla(t, m, "esc")
	m, _ = tecla(t, m, "enter")
	if m.rolagemDetalhe != 0 {
		t.Fatal("reabrir o detalhe devia voltar pro topo")
	}
}

func TestDetalhe_YCopiaJSONFormatado(t *testing.T) {
	m := modeloComResultado(t, conjuntoComTexto(`{"a":1}`))
	m, _ = tecla(t, m, "enter")
	if got := m.textoParaCopiar(); got != "{\n  \"a\": 1\n}" {
		t.Fatalf("no detalhe y devia copiar o JSON formatado, veio %q", got)
	}
	m, _ = tecla(t, m, "esc")
	if got := m.textoParaCopiar(); got != `{"a":1}` {
		t.Fatalf("na grade y devia copiar o valor cru, veio %q", got)
	}
}
