package foundation

import (
	"os"
	"testing"

	"github.com/Orthic-Labs/legion/internal/testkit"
)

func TestMain(m *testing.M) { os.Exit(testkit.Main(m, 6)) }

func TestInputs(t *testing.T) { testkit.Inputs() }
