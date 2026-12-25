package main

import (
	"bytes"
	"errors"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

func TestMain(m *testing.M) {
	if os.Getenv("CHROMA_TEST_RUN_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// chromaCommand runs main in a child process, as it exits on failure.
func chromaCommand(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...) //nolint:gosec
	cmd.Env = append(os.Environ(), "CHROMA_TEST_RUN_MAIN=1")
	return cmd
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertExitCode(t *testing.T, expected int, err error) {
	t.Helper()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != expected {
		t.Fatalf("expected exit status %d, got %v", expected, err)
	}
}

func TestWriteErrorFails(t *testing.T) {
	source := writeFile(t, "a.go", "package a\n")
	readOnly, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()

	var stderr bytes.Buffer
	cmd := chromaCommand(t, source)
	cmd.Stdout = readOnly
	cmd.Stderr = &stderr
	assertExitCode(t, 1, cmd.Run())
	if stderr.Len() == 0 {
		t.Fatal("expected the write error to be reported")
	}
}

func TestFailKeepsEarlierOutput(t *testing.T) {
	source := writeFile(t, "a.go", "package a\n")
	unknown := writeFile(t, "b.unknown", "zzz\n")

	output, err := chromaCommand(t, "--fail", "--formatter=noop", source, unknown).Output()
	assertExitCode(t, 1, err)
	if string(output) != "package a\n" {
		t.Fatalf("expected the first file to be written, got %q", output)
	}
}

func TestHTMLLinesStyleAppliesToTable(t *testing.T) {
	output, err := chromaCommand(t, "--html", "--html-styles", "--html-lines", "--html-lines-table", "--html-lines-style=#ff0000").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{".ln {", ".lnt {"} {
		_, rule, _ := strings.Cut(string(output), ".chroma "+class)
		rule, _, _ = strings.Cut(rule, "}")
		if !strings.Contains(rule, "color: #ff0000") {
			t.Errorf("expected %s to use the line number style, got %q", class, rule)
		}
	}
}

func TestSelexerExplicitXMLFile(t *testing.T) {
	t.Chdir(t.TempDir())
	selector := cli.Lexer
	t.Cleanup(func() { cli.Lexer = selector })

	const definition = `<lexer>
  <config><name>Local C++</name></config>
  <rules>
    <state name="root">
      <rule pattern="int\b"><token type="KeywordType"/></rule>
      <rule pattern=".+"><token type="Text"/></rule>
    </state>
  </rules>
</lexer>`
	const input = "int main() { return 0; }"
	outside := filepath.Join(t.TempDir(), "outside.xml")
	for _, path := range []string{"local.xml", outside} {
		if err := os.WriteFile(path, []byte(definition), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"local.xml", "./local.xml", outside} {
		t.Run(name, func(t *testing.T) {
			cli.Lexer = name
			lexer, err := selexer("source.cpp", input)
			if err != nil {
				t.Fatal(err)
			}
			if lexer == nil || lexer.Config().Name != "Local C++" {
				t.Fatalf("expected local lexer for %q, got %v", name, lexer)
			}
			iterator, err := lexer.Tokenise(input)
			if err != nil {
				t.Fatal(err)
			}
			first, stop := iter.Pull(iterator)
			defer stop()
			token, ok := first()
			if !ok || token.Type != chroma.KeywordType || token.Value != "int" {
				t.Fatalf("expected int keyword token, got %v", token)
			}
		})
	}
}

func TestSelexerKeepsBuiltinXMLSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	selector := cli.Lexer
	t.Cleanup(func() { cli.Lexer = selector })

	for _, name := range []string{"xml", "missing.xml"} {
		t.Run(name, func(t *testing.T) {
			cli.Lexer = name
			lexer, err := selexer("", "<tag />")
			if err != nil {
				t.Fatal(err)
			}
			if lexer == nil || lexer.Config().Name != "XML" {
				t.Fatalf("expected built-in XML lexer for %q, got %v", name, lexer)
			}
		})
	}
}
