package ui

import "strings"

// blocoNaLinha devolve o trecho entre linhas em branco que contem a linha do
// cursor — varias consultas no editor, roda so a que o cursor esta em cima.
func blocoNaLinha(texto string, linha int) string {
	linhas := strings.Split(texto, "\n")
	if len(linhas) == 0 {
		return ""
	}
	linha = limitar(linha, 0, len(linhas)-1)
	if strings.TrimSpace(linhas[linha]) == "" {
		return ""
	}
	inicio, fim := linha, linha
	for inicio > 0 && strings.TrimSpace(linhas[inicio-1]) != "" {
		inicio--
	}
	for fim < len(linhas)-1 && strings.TrimSpace(linhas[fim+1]) != "" {
		fim++
	}
	return strings.Join(linhas[inicio:fim+1], "\n")
}
