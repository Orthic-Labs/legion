package council

import (
	"fmt"
	"os"
	"testing"

	"github.com/Orthic-Labs/legion/internal/testkit"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "council-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := testkit.Main(m, 6)
	os.RemoveAll(home)
	os.Exit(code)
}

func TestInputs(t *testing.T) { testkit.Inputs() }
