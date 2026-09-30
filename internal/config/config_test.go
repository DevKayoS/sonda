package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gravar(t *testing.T, conteudo string, modo os.FileMode) string {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(caminho, []byte(conteudo), modo); err != nil {
		t.Fatal(err)
	}
	return caminho
}

const exemploValido = `{
  "servidores": [
    {
      "nome": "prod",
      "host": "10.0.0.1",
      "bancos": ["LampDB", "LampLogDB"],
      "usuarios": [
        {"nome": "leitura", "senha": "x"},
        {"nome": "app", "senha_env": "SONDA_TESTE_SENHA"}
      ]
    }
  ]
}`

func TestCarregar_ExpandeServidorBancoUsuario(t *testing.T) {
	t.Setenv("SONDA_TESTE_SENHA", "do-env")
	cfg, err := Carregar(gravar(t, exemploValido, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	var rotulos []string
	for _, c := range cfg.Conexoes {
		rotulos = append(rotulos, c.Rotulo())
	}
	esperado := "prod_LampDB(leitura) prod_LampDB(app) prod_LampLogDB(leitura) prod_LampLogDB(app)"
	if got := strings.Join(rotulos, " "); got != esperado {
		t.Fatalf("rotulos = %q, esperado %q", got, esperado)
	}
	if cfg.Conexoes[1].Senha != "do-env" {
		t.Fatalf("senha_env nao resolvida: %q", cfg.Conexoes[1].Senha)
	}
}

func TestCarregar_AplicaPadroes(t *testing.T) {
	t.Setenv("SONDA_TESTE_SENHA", "x")
	cfg, err := Carregar(gravar(t, exemploValido, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LimiteLinhas != LimiteLinhasPadrao || cfg.Timeout() != TimeoutPadrao {
		t.Fatalf("padroes nao aplicados: %+v", cfg)
	}
	if cfg.Conexoes[0].Porta != PortaPadrao {
		t.Fatalf("porta padrao nao aplicada: %d", cfg.Conexoes[0].Porta)
	}
}

func TestCarregar_RecusaPermissaoAberta(t *testing.T) {
	_, err := Carregar(gravar(t, exemploValido, 0o644))
	if err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("esperava recusa por permissao, veio %v", err)
	}
}

func TestCarregar_Invalidos(t *testing.T) {
	casos := map[string]string{
		"sem servidores":  `{"servidores": []}`,
		"sem host":        `{"servidores":[{"nome":"a","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]}]}`,
		"sem banco":       `{"servidores":[{"nome":"a","host":"h","usuarios":[{"nome":"u","senha":"s"}]}]}`,
		"sem usuario":     `{"servidores":[{"nome":"a","host":"h","bancos":["b"]}]}`,
		"env vazia":       `{"servidores":[{"nome":"a","host":"h","bancos":["b"],"usuarios":[{"nome":"u","senha_env":"SONDA_NAO_EXISTE"}]}]}`,
		"nome repetido":   `{"servidores":[{"nome":"a","host":"h","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]},{"nome":"a","host":"h","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]}]}`,
		"json quebrado":   `{`,
		"host com porta":  `{"servidores":[{"nome":"a","host":"h:1433","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]}]}`,
		"host com espaco": `{"servidores":[{"nome":"a","host":"h ","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]}]}`,
		"campo estranho":  `{"servidor": []}`,
		"limite negativo": `{"limite_linhas": -1, "servidores":[{"nome":"a","host":"h","bancos":["b"],"usuarios":[{"nome":"u","senha":"s"}]}]}`,
	}
	for nome, conteudo := range casos {
		t.Run(nome, func(t *testing.T) {
			if _, err := Carregar(gravar(t, conteudo, 0o600)); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

func TestDSN_MontaURLSemVazarSenhaNoRotulo(t *testing.T) {
	c := Conexao{Servidor: "prod", Host: "h", Porta: 1433, Instancia: "SQL01", Banco: "LampDB",
		Usuario: "u", Senha: "p@ss;word", TrustServerCertificate: true}
	dsn := c.DSN()
	for _, parte := range []string{"sqlserver://u:p%40ss;word@h:1433/SQL01", "database=LampDB", "TrustServerCertificate=true", "app+name=sonda"} {
		if !strings.Contains(dsn, parte) {
			t.Fatalf("dsn %q sem %q", dsn, parte)
		}
	}
	if strings.Contains(c.Rotulo(), "ss") {
		t.Fatal("rotulo nao pode ter senha")
	}
}

func TestSalvarExemplo_NaoSobrescreve(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "sub", "config.json")
	criado, err := SalvarExemplo(caminho)
	if err != nil || !criado {
		t.Fatalf("primeira gravacao: criado=%v err=%v", criado, err)
	}
	info, _ := os.Stat(caminho)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissao %v", info.Mode().Perm())
	}
	criado, err = SalvarExemplo(caminho)
	if err != nil || criado {
		t.Fatalf("segunda gravacao deveria ser ignorada: criado=%v err=%v", criado, err)
	}
}
