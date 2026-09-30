// Comando sonda: roda SELECT de validacao no SQL Server direto do terminal,
// escolhendo servidor_banco(usuario) numa lista vinda de um arquivo local.
package main

import (
	"fmt"
	"os"

	"github.com/DevKayoS/sonda/internal/banco"
	"github.com/DevKayoS/sonda/internal/config"
	"github.com/DevKayoS/sonda/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

const ajuda = `sonda — consulta de validacao no SQL Server pelo terminal

uso:
  sonda            abre a tela
  sonda config     grava um config.json de exemplo (0600) e mostra o caminho
  sonda --help     esta ajuda

configuracao (~/.config/sonda/config.json, precisa ser chmod 600):
  cada servidor lista bancos e usuarios; a lista da tela e toda combinacao
  servidor_banco(usuario). A senha vai em "senha" ou, para nao ficar em disco,
  em "senha_env" com o nome de uma variavel de ambiente.

so leitura:
  INSERT/UPDATE/DELETE/MERGE/EXEC/DDL sao barrados antes de ir ao banco, e a
  consulta roda numa transacao que sempre sofre rollback.

teclas:
  tab / shift+tab   troca de painel         F5        roda o editor inteiro
  ctrl+r            roda o bloco sob o cursor (separado por linha em branco)
  ctrl+p / ctrl+n   historico de consultas  esc       cancela a consulta
  ctrl+espaco       sugestoes (abrem sozinhas ao digitar; tab completa)
  resultado:  hjkl mover · enter ve a celula inteira · y copia celula
              Y copia linha · c copia tudo em TSV · [ ] troca result set
  ctrl+c            sai
`

func main() {
	if err := executar(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func executar() error {
	caminho, err := config.CaminhoPadrao()
	if err != nil {
		return err
	}

	switch comando() {
	case "--help", "-h", "help":
		fmt.Print(ajuda)
		return nil
	case "config":
		return gravarExemplo(caminho)
	case "":
		return abrir(caminho)
	default:
		return fmt.Errorf("comando desconhecido %q — veja `sonda --help`", comando())
	}
}

func abrir(caminho string) error {
	cfg, err := config.Carregar(caminho)
	if err != nil {
		return err
	}
	historico, err := ui.CaminhoHistoricoPadrao()
	if err != nil {
		return err
	}

	exec := banco.NovoExecutor(cfg.LimiteLinhas, cfg.Timeout())
	defer exec.Fechar()

	ui.HabilitarTrueColor()
	modelo := ui.NovoModelo(ui.Opcoes{Executor: exec, Config: cfg, CaminhoHistorico: historico})
	_, err = tea.NewProgram(modelo, tea.WithAltScreen()).Run()
	return err
}

func gravarExemplo(caminho string) error {
	criado, err := config.SalvarExemplo(caminho)
	if err != nil {
		return err
	}
	if !criado {
		fmt.Printf("config ja existe em %s (nao sobrescrevi)\n", caminho)
		return nil
	}
	fmt.Printf("config de exemplo gravada em %s (0600)\n", caminho)
	fmt.Println("edite os servidores, bancos e usuarios e rode `sonda`.")
	return nil
}

func comando() string {
	if len(os.Args) < 2 {
		return ""
	}
	return os.Args[1]
}
