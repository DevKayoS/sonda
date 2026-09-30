// Package ui monta a interface de terminal da sonda sobre bubbletea.
package ui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Paleta Kanagawa — dragon no escuro, lotus no claro —, a mesma da torre, do
// agentdeck e do nvim, para a sonda nao destoar do resto do terminal.
var (
	corTexto   = lipgloss.AdaptiveColor{Light: "#545464", Dark: "#c5c9c5"} // lotusInk1 / dragonWhite
	corSuave   = lipgloss.AdaptiveColor{Light: "#8a8980", Dark: "#737c73"} // lotusGray3 / dragonAsh
	corBorda   = lipgloss.AdaptiveColor{Light: "#d5cea3", Dark: "#393836"} // lotusWhite0 / dragonBlack5
	corAcento  = lipgloss.AdaptiveColor{Light: "#836f4a", Dark: "#c4b28a"} // lotusYellow2 / dragonYellow
	corVioleta = lipgloss.AdaptiveColor{Light: "#624c83", Dark: "#8992a7"} // lotusViolet4 / dragonViolet
	corCiano   = lipgloss.AdaptiveColor{Light: "#597b75", Dark: "#8ea4a2"} // lotusAqua / dragonAqua
	corVerde   = lipgloss.AdaptiveColor{Light: "#6f894e", Dark: "#87a987"} // lotusGreen / dragonGreen
	corVermel  = lipgloss.AdaptiveColor{Light: "#c84053", Dark: "#c4746e"} // lotusRed / dragonRed
	corAmarel  = lipgloss.AdaptiveColor{Light: "#77713f", Dark: "#dca561"} // lotusYellow / autumnYellow
	corFundo   = lipgloss.AdaptiveColor{Light: "#f2ecbc", Dark: "#181616"} // lotusWhite3 / dragonBlack3
)

// Pontas do degrade do titulo: as mesmas da torre e da barra do tmux.
const (
	gradienteTituloInicio = "#c4746e"
	gradienteTituloFim    = "#c4b28a"
)

var (
	estiloTexto  = lipgloss.NewStyle().Foreground(corTexto)
	estiloSuave  = lipgloss.NewStyle().Foreground(corSuave)
	estiloFraco  = lipgloss.NewStyle().Foreground(corBorda)
	estiloAcento = lipgloss.NewStyle().Foreground(corAcento).Bold(true)
	estiloErro   = lipgloss.NewStyle().Foreground(corVermel)
	estiloAviso  = lipgloss.NewStyle().Foreground(corAmarel)
	estiloNulo   = lipgloss.NewStyle().Foreground(corSuave).Italic(true)
	estiloCabeca = lipgloss.NewStyle().Foreground(corCiano).Bold(true)

	estiloSelecao = lipgloss.NewStyle().
			Foreground(corFundo).
			Background(corAcento).
			Bold(true)

	estiloRodape = lipgloss.NewStyle().Foreground(corSuave).Padding(0, 1)
)

// molduraPainel: o painel em foco ganha a borda de acento, como na torre.
func molduraPainel(focado bool) lipgloss.Style {
	cor := corBorda
	if focado {
		cor = corAcento
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cor).
		Padding(0, 1)
}

// tituloPainel e a primeira linha de dentro do painel.
func tituloPainel(texto string, focado bool) string {
	if focado {
		return estiloAcento.Render(texto)
	}
	return estiloSuave.Bold(true).Render(texto)
}

// HabilitarTrueColor fixa 24 bits quando o terminal aguenta. O tmux nao repassa
// COLORTERM por padrao e a paleta cairia para 256 cores (mesma logica do
// agentdeck).
func HabilitarTrueColor() {
	if os.Getenv("SONDA_TRUECOLOR") == "0" {
		return
	}
	colorterm := strings.ToLower(os.Getenv("COLORTERM"))
	term := os.Getenv("TERM")
	if os.Getenv("SONDA_TRUECOLOR") == "1" ||
		colorterm == "truecolor" || colorterm == "24bit" ||
		(strings.Contains(term, "256color") && os.Getenv("TMUX") != "") {
		lipgloss.SetColorProfile(termenv.TrueColor)
	}
}

// degrade pinta o texto indo de uma cor a outra, letra a letra.
func degrade(texto, inicioHex, fimHex string) string {
	r := []rune(texto)
	if len(r) < 2 {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(inicioHex)).Bold(true).Render(texto)
	}
	ini, fim := hexParaRGB(inicioHex), hexParaRGB(fimHex)
	var b strings.Builder
	for i, c := range r {
		t := float64(i) / float64(len(r)-1)
		cor := rgbParaHex(
			interpolar(ini[0], fim[0], t),
			interpolar(ini[1], fim[1], t),
			interpolar(ini[2], fim[2], t),
		)
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(cor)).Bold(true).Render(string(c)))
	}
	return b.String()
}

func hexParaRGB(h string) [3]int {
	var rgb [3]int
	h = strings.TrimPrefix(h, "#")
	for i := 0; i < 3 && len(h) >= (i+1)*2; i++ {
		rgb[i] = hexByte(h[i*2 : i*2+2])
	}
	return rgb
}

func hexByte(s string) int {
	v := 0
	for _, c := range strings.ToLower(s) {
		v *= 16
		switch {
		case c >= '0' && c <= '9':
			v += int(c - '0')
		case c >= 'a' && c <= 'f':
			v += int(c-'a') + 10
		}
	}
	return v
}

func interpolar(a, b int, t float64) int {
	return a + int(float64(b-a)*t+0.5)
}

func rgbParaHex(r, g, b int) string {
	const digitos = "0123456789abcdef"
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []int{r, g, b} {
		out[1+i*2] = digitos[v/16]
		out[2+i*2] = digitos[v%16]
	}
	return string(out)
}
