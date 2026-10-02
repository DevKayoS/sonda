package ui

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// O banco guarda JSON em varchar/nvarchar, entao nao ha tipo para olhar: a
// celula vira JSON so quando o texto e um objeto ou lista valido.

const recuoJSON = "  "

var (
	estiloJSONChave   = lipgloss.NewStyle().Foreground(corCiano)
	estiloJSONTexto   = lipgloss.NewStyle().Foreground(corVerde)
	estiloJSONNumero  = lipgloss.NewStyle().Foreground(corVioleta)
	estiloJSONLiteral = lipgloss.NewStyle().Foreground(corAmarel)
)

// pareceJSON so aceita objeto e lista: numero e string soltos tambem sao JSON
// valido, mas formatar "42" nao ajuda ninguem.
func pareceJSON(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || (s[0] != '{' && s[0] != '[') {
		return false
	}
	return json.Valid([]byte(s))
}

// formatarJSON indenta o JSON para o detalhe. ok=false quando nao e JSON.
func formatarJSON(s string) (string, bool) {
	if !pareceJSON(s) {
		return "", false
	}
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(strings.TrimSpace(s)), "", recuoJSON); err != nil {
		return "", false
	}
	return b.String(), true
}

// compactarJSON tira a indentacao para o JSON caber numa celula da grade.
// Texto que nao e JSON volta igual.
func compactarJSON(s string) string {
	if !pareceJSON(s) {
		return s
	}
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(strings.TrimSpace(s))); err != nil {
		return s
	}
	return b.String()
}

// colorirJSON pinta um JSON ja valido. Cada token e pintado sozinho e quebra
// de linha fica fora do estilo, para o texto poder ser cortado por linha.
func colorirJSON(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '"':
			fim := fimDaString(s, i)
			estilo := estiloJSONTexto
			if proximoNaoEspaco(s, fim) == ':' {
				estilo = estiloJSONChave
			}
			b.WriteString(estilo.Render(s[i:fim]))
			i = fim
		case strings.IndexByte("{}[]:,", c) >= 0:
			b.WriteString(estiloFraco.Render(string(c)))
			i++
		case c == ' ' || c == '\n' || c == '\t' || c == '\r':
			b.WriteByte(c)
			i++
		default:
			fim := i
			for fim < len(s) && strings.IndexByte("{}[]:,\" \n\t\r", s[fim]) < 0 {
				fim++
			}
			b.WriteString(estiloDoValor(s[i:fim]).Render(s[i:fim]))
			i = fim
		}
	}
	return b.String()
}

// fimDaString devolve o indice logo depois da aspa que fecha a string.
func fimDaString(s string, inicio int) int {
	for i := inicio + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(s)
}

func proximoNaoEspaco(s string, de int) byte {
	for i := de; i < len(s); i++ {
		if c := s[i]; c != ' ' && c != '\n' && c != '\t' && c != '\r' {
			return c
		}
	}
	return 0
}

func estiloDoValor(v string) lipgloss.Style {
	if v == "true" || v == "false" || v == "null" {
		return estiloJSONLiteral
	}
	return estiloJSONNumero
}
