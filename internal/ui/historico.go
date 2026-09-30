package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxHistorico = 200

// historico guarda as ultimas consultas rodadas, a mais recente no fim.
type historico struct {
	caminho   string
	consultas []string
}

// CaminhoHistoricoPadrao e ~/.local/state/sonda/historico.json.
func CaminhoHistoricoPadrao() (string, error) {
	if base := os.Getenv("XDG_STATE_HOME"); base != "" {
		return filepath.Join(base, "sonda", "historico.json"), nil
	}
	casa, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("descobrir pasta do historico: %w", err)
	}
	return filepath.Join(casa, ".local", "state", "sonda", "historico.json"), nil
}

// carregarHistorico nao falha por arquivo ausente: primeira execucao.
func carregarHistorico(caminho string) (historico, error) {
	h := historico{caminho: caminho}
	if caminho == "" {
		return h, nil
	}
	bruto, err := os.ReadFile(caminho)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return h, fmt.Errorf("ler historico: %w", err)
	}
	if err := json.Unmarshal(bruto, &h.consultas); err != nil {
		return h, fmt.Errorf("historico %s corrompido: %w", caminho, err)
	}
	return h, nil
}

// com devolve um historico novo com a consulta no fim, sem repetir a ultima.
func (h historico) com(consulta string) historico {
	consulta = strings.TrimSpace(consulta)
	if consulta == "" || (len(h.consultas) > 0 && h.consultas[len(h.consultas)-1] == consulta) {
		return h
	}
	novas := append(append([]string{}, h.consultas...), consulta)
	if len(novas) > maxHistorico {
		novas = novas[len(novas)-maxHistorico:]
	}
	return historico{caminho: h.caminho, consultas: novas}
}

// salvar grava com 0600: consulta pode ter CPF, nome de cliente etc.
func (h historico) salvar() error {
	if h.caminho == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.caminho), 0o700); err != nil {
		return fmt.Errorf("criar pasta do historico: %w", err)
	}
	bruto, err := json.MarshalIndent(h.consultas, "", "  ")
	if err != nil {
		return err
	}
	// Grava em temporario e renomeia: queda no meio nao deixa JSON cortado.
	tmp, err := os.CreateTemp(filepath.Dir(h.caminho), ".historico-*.json")
	if err != nil {
		return fmt.Errorf("gravar historico: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(bruto); err != nil {
		tmp.Close()
		return fmt.Errorf("gravar historico: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("gravar historico: %w", err)
	}
	if err := os.Rename(tmp.Name(), h.caminho); err != nil {
		return fmt.Errorf("gravar historico: %w", err)
	}
	return nil
}

// item devolve a consulta na posicao contada a partir do fim (1 = ultima).
func (h historico) item(deTras int) (string, bool) {
	if deTras < 1 || deTras > len(h.consultas) {
		return "", false
	}
	return h.consultas[len(h.consultas)-deTras], true
}
