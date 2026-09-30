// Package config le o arquivo local com os servidores, bancos e usuarios que a
// sonda pode consultar. O arquivo guarda senha, entao so e aceito com
// permissao 0600 e nunca sai da maquina.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	LimiteLinhasPadrao = 1000
	TimeoutPadrao      = 30 * time.Second
	PortaPadrao        = 1433
)

// Arquivo e o formato do config.json como o usuario escreve.
type Arquivo struct {
	LimiteLinhas    int        `json:"limite_linhas,omitempty"`
	TimeoutSegundos int        `json:"timeout_segundos,omitempty"`
	Servidores      []Servidor `json:"servidores"`
}

type Servidor struct {
	Nome                   string    `json:"nome"`
	Host                   string    `json:"host"`
	Porta                  int       `json:"porta,omitempty"`
	Instancia              string    `json:"instancia,omitempty"`
	TrustServerCertificate bool      `json:"trust_server_certificate,omitempty"`
	Bancos                 []string  `json:"bancos"`
	Usuarios               []Usuario `json:"usuarios"`
}

// Usuario aceita a senha direto no arquivo ou o nome de uma variavel de
// ambiente, para quem prefere nao deixar a senha em disco.
type Usuario struct {
	Nome     string `json:"nome"`
	Senha    string `json:"senha,omitempty"`
	SenhaEnv string `json:"senha_env,omitempty"`
}

// Conexao e uma combinacao servidor × banco × usuario — cada linha da lista.
type Conexao struct {
	Servidor               string
	Host                   string
	Porta                  int
	Instancia              string
	Banco                  string
	Usuario                string
	Senha                  string
	TrustServerCertificate bool
}

// Config e o resultado validado e expandido.
type Config struct {
	LimiteLinhas    int
	TimeoutSegundos int
	Conexoes        []Conexao
}

func (c Config) Timeout() time.Duration {
	return time.Duration(c.TimeoutSegundos) * time.Second
}

// Rotulo e o nome da conexao na lista: servidor_banco(usuario).
func (c Conexao) Rotulo() string {
	return fmt.Sprintf("%s_%s(%s)", c.Servidor, c.Banco, c.Usuario)
}

// DSN monta a URL do go-mssqldb. Montar via url.URL escapa senha com ; @ etc.
func (c Conexao) DSN() string {
	q := url.Values{}
	q.Set("database", c.Banco)
	q.Set("app name", "sonda")
	if c.TrustServerCertificate {
		q.Set("TrustServerCertificate", "true")
	}
	u := url.URL{
		Scheme:   "sqlserver",
		User:     url.UserPassword(c.Usuario, c.Senha),
		Host:     c.Host + ":" + strconv.Itoa(c.Porta),
		RawQuery: q.Encode(),
	}
	if c.Instancia != "" {
		u.Path = "/" + c.Instancia
	}
	return u.String()
}

// CaminhoPadrao e ~/.config/sonda/config.json (ou $XDG_CONFIG_HOME).
func CaminhoPadrao() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("descobrir pasta de config: %w", err)
	}
	return filepath.Join(base, "sonda", "config.json"), nil
}

// Carregar le, confere a permissao, valida e expande o arquivo.
func Carregar(caminho string) (Config, error) {
	info, err := os.Stat(caminho)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("config nao encontrada em %s — rode `sonda config` para gerar um exemplo", caminho)
	}
	if err != nil {
		return Config{}, fmt.Errorf("ler config: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return Config{}, fmt.Errorf("%s tem senha e esta com permissao %v — rode `chmod 600 %s`", caminho, info.Mode().Perm(), caminho)
	}

	bruto, err := os.ReadFile(caminho)
	if err != nil {
		return Config{}, fmt.Errorf("ler config: %w", err)
	}
	var arq Arquivo
	dec := json.NewDecoder(bytes.NewReader(bruto))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&arq); err != nil {
		return Config{}, fmt.Errorf("config %s invalida: %w", caminho, err)
	}
	return expandir(arq)
}

func expandir(arq Arquivo) (Config, error) {
	if arq.LimiteLinhas < 0 || arq.TimeoutSegundos < 0 {
		return Config{}, errors.New("limite_linhas e timeout_segundos nao podem ser negativos")
	}
	if len(arq.Servidores) == 0 {
		return Config{}, errors.New("config sem servidores")
	}

	cfg := Config{
		LimiteLinhas:    valorOuPadrao(arq.LimiteLinhas, LimiteLinhasPadrao),
		TimeoutSegundos: valorOuPadrao(arq.TimeoutSegundos, int(TimeoutPadrao/time.Second)),
	}
	vistos := map[string]bool{}
	for i, s := range arq.Servidores {
		conexoes, err := expandirServidor(s)
		if err != nil {
			return Config{}, fmt.Errorf("servidores[%d]: %w", i, err)
		}
		for _, c := range conexoes {
			if vistos[c.Rotulo()] {
				return Config{}, fmt.Errorf("conexao %s repetida", c.Rotulo())
			}
			vistos[c.Rotulo()] = true
		}
		cfg.Conexoes = append(cfg.Conexoes, conexoes...)
	}
	return cfg, nil
}

func expandirServidor(s Servidor) ([]Conexao, error) {
	switch {
	case strings.TrimSpace(s.Nome) == "":
		return nil, errors.New("falta nome")
	case strings.TrimSpace(s.Host) == "":
		return nil, fmt.Errorf("%s: falta host", s.Nome)
	case strings.ContainsAny(s.Host, " /\\@:,?#") || strings.ContainsAny(s.Instancia, " /@:?#"):
		return nil, fmt.Errorf("%s: host so com nome ou IP (porta vai em \"porta\", instancia em \"instancia\")", s.Nome)
	case len(s.Bancos) == 0:
		return nil, fmt.Errorf("%s: falta pelo menos um banco", s.Nome)
	case len(s.Usuarios) == 0:
		return nil, fmt.Errorf("%s: falta pelo menos um usuario", s.Nome)
	}

	var conexoes []Conexao
	for _, banco := range s.Bancos {
		for _, u := range s.Usuarios {
			senha, err := resolverSenha(u)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Nome, err)
			}
			conexoes = append(conexoes, Conexao{
				Servidor:               s.Nome,
				Host:                   s.Host,
				Porta:                  valorOuPadrao(s.Porta, PortaPadrao),
				Instancia:              s.Instancia,
				Banco:                  banco,
				Usuario:                u.Nome,
				Senha:                  senha,
				TrustServerCertificate: s.TrustServerCertificate,
			})
		}
	}
	return conexoes, nil
}

func resolverSenha(u Usuario) (string, error) {
	if strings.TrimSpace(u.Nome) == "" {
		return "", errors.New("usuario sem nome")
	}
	if u.SenhaEnv == "" {
		return u.Senha, nil
	}
	senha := os.Getenv(u.SenhaEnv)
	if senha == "" {
		return "", fmt.Errorf("usuario %s: variavel %s vazia", u.Nome, u.SenhaEnv)
	}
	return senha, nil
}

func valorOuPadrao(v, padrao int) int {
	if v == 0 {
		return padrao
	}
	return v
}

// Exemplo e o conteudo gravado por `sonda config`.
func Exemplo() Arquivo {
	return Arquivo{
		LimiteLinhas:    LimiteLinhasPadrao,
		TimeoutSegundos: int(TimeoutPadrao / time.Second),
		Servidores: []Servidor{{
			Nome:                   "prod",
			Host:                   "10.0.0.10",
			Porta:                  PortaPadrao,
			TrustServerCertificate: true,
			Bancos:                 []string{"LampDB"},
			Usuarios: []Usuario{
				{Nome: "usuario.leitura", Senha: "troque-aqui"},
				{Nome: "outro.usuario", SenhaEnv: "SONDA_PROD_OUTRO"},
			},
		}},
	}
}

// SalvarExemplo grava o exemplo com 0600 sem sobrescrever um arquivo existente,
// que pode ter senhas. Devolve false quando o arquivo ja existia.
func SalvarExemplo(caminho string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		return false, fmt.Errorf("criar pasta de config: %w", err)
	}
	bruto, err := json.MarshalIndent(Exemplo(), "", "  ")
	if err != nil {
		return false, err
	}
	f, err := os.OpenFile(caminho, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("gravar config: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(bruto, '\n')); err != nil {
		return false, fmt.Errorf("gravar config: %w", err)
	}
	return true, nil
}
