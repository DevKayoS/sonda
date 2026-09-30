package ui

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"unicode/utf16"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"
)

// clipWSL e o clip.exe do Windows. O caminho e fixo porque o /mnt/c pode estar
// fora do PATH do WSL (deixa o shell lento).
const clipWSL = "/mnt/c/Windows/System32/clip.exe"

type msgCopiado struct {
	descricao string
	err       error
}

// copiar manda o texto para a area de transferencia fora do loop da tela.
// No WSL vai pelo clip.exe (funciona dentro do tmux); fora dele, OSC 52.
func copiar(texto, descricao string) tea.Cmd {
	return func() tea.Msg {
		if _, err := os.Stat(clipWSL); err == nil {
			return msgCopiado{descricao: descricao, err: copiarClipExe(texto)}
		}
		termenv.Copy(texto)
		return msgCopiado{descricao: descricao}
	}
}

// copiarClipExe manda UTF-16LE com BOM: e o unico jeito do clip.exe nao
// estragar acento.
func copiarClipExe(texto string) error {
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xfe})
	for _, u := range utf16.Encode([]rune(texto)) {
		if err := binary.Write(&buf, binary.LittleEndian, u); err != nil {
			return err
		}
	}
	cmd := exec.Command(clipWSL)
	cmd.Stdin = &buf
	if saida, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clip.exe: %w %s", err, saida)
	}
	return nil
}
