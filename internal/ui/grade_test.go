package ui

import (
	"strings"
	"testing"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/charmbracelet/x/ansi"
)

func conjuntoTeste(linhas int) banco.Conjunto {
	c := banco.Conjunto{Colunas: []string{"id", "nome", "observacao_muito_longa_mesmo_para_caber_aqui_inteira"}}
	for i := 0; i < linhas; i++ {
		c.Linhas = append(c.Linhas, []banco.Celula{
			{Texto: strings.Repeat("9", i%3+1)},
			{Texto: "linha\ncom quebra"},
			{Texto: "NULL", Nulo: true},
		})
	}
	return c
}

func TestNovaGrade_LargurasLimitadas(t *testing.T) {
	g := novaGrade(conjuntoTeste(3))
	if g.larguras[0] != larguraMinColuna {
		t.Fatalf("coluna curta deveria ter largura minima, veio %d", g.larguras[0])
	}
	if g.larguras[2] != larguraMaxColuna {
		t.Fatalf("coluna longa deveria ser limitada, veio %d", g.larguras[2])
	}
}

func TestRender_CabeCaEQuebraDeLinha(t *testing.T) {
	g := novaGrade(conjuntoTeste(2))
	saida := ansi.Strip(g.render(200, 10))
	linhas := strings.Split(saida, "\n")
	if len(linhas) != 4 {
		t.Fatalf("esperava cabecalho+regua+2 linhas, veio %d:\n%s", len(linhas), saida)
	}
	if !strings.Contains(linhas[0], "nome") || !strings.Contains(linhas[2], "linha↵com quebra") {
		t.Fatalf("render inesperado:\n%s", saida)
	}
}

func TestRender_NaoPassaDaLargura(t *testing.T) {
	g := novaGrade(conjuntoTeste(5))
	for _, linha := range strings.Split(g.render(40, 10), "\n") {
		if w := ansi.StringWidth(linha); w > 40+larguraMaxColuna {
			t.Fatalf("linha larga demais (%d): %q", w, ansi.Strip(linha))
		}
	}
}

func TestMover_RolaVerticalEHorizontal(t *testing.T) {
	g := novaGrade(conjuntoTeste(50))
	g = g.mover(20, 0, 10, 30)
	if g.linha != 20 || g.topo != 11 {
		t.Fatalf("rolagem vertical: linha=%d topo=%d", g.linha, g.topo)
	}
	g = g.mover(0, 2, 10, 30)
	if g.coluna != 2 || g.esquerda == 0 {
		t.Fatalf("rolagem horizontal: coluna=%d esquerda=%d", g.coluna, g.esquerda)
	}
	g = g.mover(-100, -100, 10, 30)
	if g.linha != 0 || g.coluna != 0 || g.topo != 0 || g.esquerda != 0 {
		t.Fatalf("voltar ao inicio: %+v", g)
	}
	g = g.mover(1000, 1000, 10, 30)
	if g.linha != 49 || g.coluna != 2 {
		t.Fatalf("ir ao fim: linha=%d coluna=%d", g.linha, g.coluna)
	}
}

func TestLinhaAtualTSV_NuloViraVazio(t *testing.T) {
	g := novaGrade(conjuntoTeste(1))
	if got := g.linhaAtualTSV(); got != "9\tlinha\ncom quebra\t" {
		t.Fatalf("tsv = %q", got)
	}
}

func TestGradeVazia(t *testing.T) {
	g := novaGrade(banco.Conjunto{})
	if _, _, ok := g.celulaAtual(); ok {
		t.Fatal("grade vazia nao tem celula")
	}
	_ = g.mover(1, 1, 5, 5)
	if !strings.Contains(g.render(10, 5), "sem colunas") {
		t.Fatal("render de grade vazia")
	}
}

func TestLimparControle(t *testing.T) {
	if got := textoDeCelula("a\x1b]52;c;ZXZpbA==\x07b\x9bc"); strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Fatalf("escape passou: %q", got)
	}
}
