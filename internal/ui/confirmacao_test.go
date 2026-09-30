package ui

import (
	"strings"
	"testing"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/charmbracelet/x/ansi"
)

func TestEscritaPedeConfirmacaoAntesDeRodar(t *testing.T) {
	exec := &executorFalso{res: banco.Resultado{LinhasAfetadas: 3}}
	m := modeloTeste(t, exec)
	m.editor.SetValue("update tblContrato set ConValor = 0 where ConId = 1")
	m, cmd := tecla(t, m, "f5")
	if cmd != nil || m.confirmacao == nil || m.rodando {
		t.Fatalf("escrita tem que parar na confirmacao: confirmacao=%v rodando=%v", m.confirmacao, m.rodando)
	}
	tela := ansi.Strip(m.View())
	if !strings.Contains(tela, "TEM CERTEZA") || !strings.Contains(tela, "prod_LampDB(leitura)") {
		t.Fatalf("caixa de confirmacao nao apareceu:\n%s", tela)
	}

	// enter e outras teclas nao confirmam
	for _, k := range []string{"enter", "y", "x"} {
		m, _ = tecla(t, m, k)
	}
	if len(exec.escritas) != 0 || m.confirmacao == nil {
		t.Fatalf("so s confirma: escritas=%v", exec.escritas)
	}

	m, cmd = tecla(t, m, "s")
	m = executarCmd(m, cmd)
	if len(exec.escritas) != 1 || len(exec.consultas) != 0 {
		t.Fatalf("escritas=%v consultas=%v", exec.escritas, exec.consultas)
	}
	if tela := ansi.Strip(m.View()); !strings.Contains(tela, "3 linhas afetadas") {
		t.Fatalf("recibo do commit nao apareceu:\n%s", tela)
	}
}

func TestEscritaCancelada(t *testing.T) {
	for _, k := range []string{"n", "esc"} {
		exec := &executorFalso{}
		m := modeloTeste(t, exec)
		m.editor.SetValue("exec dbo.spQualquer 1")
		m, _ = tecla(t, m, "f5")
		m, cmd := tecla(t, m, k)
		executarCmd(m, cmd)
		if len(exec.escritas) != 0 || m.confirmacao != nil || !strings.Contains(m.aviso, "cancelada") {
			t.Fatalf("%s: escritas=%v aviso=%q", k, exec.escritas, m.aviso)
		}
	}
}

func TestConfirmacaoAvisaSemWhere(t *testing.T) {
	m := modeloTeste(t, &executorFalso{})
	m.editor.SetValue("delete from tblContrato")
	m, _ = tecla(t, m, "f5")
	if tela := ansi.Strip(m.View()); !strings.Contains(tela, "sem WHERE") {
		t.Fatalf("aviso de sem WHERE nao apareceu:\n%s", tela)
	}
}
