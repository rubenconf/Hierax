package calls

import (
	"strings"
	"testing"
)

func TestComment_sectionAndKeys(t *testing.T) {
	ls := strings.Split("// Orders. Everything below.\n/// Charges. password = \"invented-123\"\nvoid charge();", "\n")
	if c := comment(ls, 3); !strings.HasPrefix(c, "Charges.") || strings.Contains(c, "invented") {
		t.Errorf("comment = %q", c)
	}
}

func TestComment(t *testing.T) {
	ls := strings.Split("// loose\n\n/// Saves the orders.\n/// One at a time.\ntemplate <class T>\nclass Store {\n/**\n * ======\n * Charges.\n */\nclass Till {", "\n")
	if c := comment(ls, 6); c != "Saves the orders. One at a time." {
		t.Errorf("with ///: %q", c)
	}
	if c := comment(ls, 11); c != "Charges." {
		t.Errorf("with /** */: %q", c)
	}
	if c := comment(ls, 99); c != "" {
		t.Errorf("outside the file: %q", c)
	}
}
