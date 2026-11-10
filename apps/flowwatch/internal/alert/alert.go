// Package alert envía el aviso de flujo caído. Por defecto escribe a un archivo
// o ejecuta un comando; en producción se usa `hermes send`.
package alert

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Notifier struct {
	// Cmd y Args definen el emisor, ej: hermes send --group <id> <texto>.
	Cmd  string
	Args []string
	// File, si está definido, anexa cada alerta (útil para pruebas).
	File string
}

func (n *Notifier) Message(flow string, consec int64, errMsg, runID string) string {
	return fmt.Sprintf("FlowWatch: %s lleva %d fallos seguidos. Último: %s (run %s)",
		flow, consec, strings.TrimSpace(errMsg), runID)
}

func (n *Notifier) Send(ctx context.Context, msg string) error {
	if n.File != "" {
		f, err := os.OpenFile(n.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = fmt.Fprintf(f, "%s\n", msg)
		return err
	}
	if n.Cmd == "" {
		return nil
	}
	args := append(append([]string{}, n.Args...), msg)
	cmd := exec.CommandContext(ctx, n.Cmd, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v (%s)", n.Cmd, err, strings.TrimSpace(string(out)))
	}
	return nil
}
