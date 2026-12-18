package input

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// One shared reader for all of stdin; creating a new buffered reader per call
// silently drops input that the previous reader had already buffered.
var stdin = bufio.NewReader(os.Stdin)

// ReadInput prints prompt and reads one line. Returns io.EOF on Ctrl-D.
func ReadInput(prompt string) (string, error) {
	fmt.Print(prompt)
	line, err := stdin.ReadString('\n')
	if err != nil {
		if err == io.EOF && line != "" {
			return strings.TrimSpace(line), nil
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// Confirm asks a yes/no question. Enter alone means yes.
func Confirm(question string) bool {
	for {
		fmt.Printf("%s [Y/n]: ", question)
		line, err := stdin.ReadString('\n')
		v := strings.TrimSpace(strings.ToLower(line))
		if err != nil && v == "" {
			fmt.Println()
			return false
		}
		switch v {
		case "", "y", "yes":
			return true
		case "n", "no":
			return false
		}
		fmt.Println("Please type y or n.")
	}
}

// ConfirmTyped requires the user to type the word "yes" in full.
func ConfirmTyped(question string) bool {
	fmt.Printf("%s Type yes to run it: ", question)
	line, _ := stdin.ReadString('\n')
	if line == "" {
		fmt.Println()
	}
	return strings.TrimSpace(strings.ToLower(line)) == "yes"
}
