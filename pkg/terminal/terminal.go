// Package terminal centralises interactive-console decisions and reads.
package terminal

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"golang.org/x/term"
)

var (
	readerMu sync.Mutex
	reader   *bufio.Reader
)

// IsInteractive reports whether both sides of the console are a terminal.
// Redirected stdin or stdout must never trigger a blocking prompt.
func IsInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// ReadLine reads one answer through a single shared buffered reader. Creating
// a new reader for every question can consume the following answer into the
// previous reader's buffer, which is especially visible when input is piped.
func ReadLine(prompt string) (string, error) {
	readerMu.Lock()
	defer readerMu.Unlock()
	if reader == nil {
		reader = bufio.NewReader(os.Stdin)
	}
	fmt.Print(prompt)
	line, err := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	if err == io.EOF && line != "" {
		return line, nil
	}
	return line, err
}

// ResetForTests lets tests replace stdin without retaining a buffered reader
// from a previous test. It is not used by production code.
func ResetForTests() {
	readerMu.Lock()
	reader = nil
	readerMu.Unlock()
}
