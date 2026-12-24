package escrow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// analyze writes content to a file in a new directory and analyzes it.
func analyze(t *testing.T, content []byte) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "deposit.xml")
	if err := os.WriteFile(path, content, 0o600); err != nil { //nolint:gosec // G703: the path is under t.TempDir()
		t.Fatal(err)
	}
	c, err := NewStreamingEscrowAnalysisController(path)
	if err != nil {
		t.Fatal(err)
	}
	return c.AnalyzeStreaming()
}

func TestAnalyzeStreaming_Deposit(t *testing.T) {
	deposit, err := os.ReadFile(filepath.Join("..", "..", "..", "application", "rdevalidate", "testdata", "deposit_wrong_tld.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := analyze(t, deposit); err != nil {
		t.Fatalf("a deposit with a header is analyzed without error, got %v", err)
	}
}

// The parser only logs a missing deposit or header tag; the command must not
// report such a file as analyzed.
func TestAnalyzeStreaming_NotADeposit(t *testing.T) {
	for name, tc := range map[string]struct{ xml, want string }{
		"no deposit tag": {`<notes><note>not a deposit</note></notes>`, "no deposit tag"},
		"no header tag":  {`<rde:deposit xmlns:rde="urn:ietf:params:xml:ns:rde-1.0" type="FULL" id="d1"><rde:watermark>2026-01-01T00:00:00Z</rde:watermark></rde:deposit>`, "no header tag"},
	} {
		t.Run(name, func(t *testing.T) {
			err := analyze(t, []byte(tc.xml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}
