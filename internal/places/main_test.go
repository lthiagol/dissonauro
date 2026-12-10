package places

import (
	"os"
	"testing"

	"github.com/lthiagol/dissonauro/internal/icons"
)

// The tests draw with the plain set, the look before Nerd Font icons.
// nerd_test.go switches to the nerd set where it checks the icons.
func TestMain(m *testing.M) {
	icons.Use("plain")
	os.Exit(m.Run())
}
