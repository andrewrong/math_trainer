package mathtrainer

import (
	"os"
	"strings"
	"testing"
)

// covers: A1
// covers: A3
func TestDeployFilesUseKeeperVariables(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"compose.yaml", "docs/docker.md"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if strings.Contains(text, "CREW_") {
				t.Errorf("%s still names a CREW_ variable", path)
			}
			for _, name := range []string{"KEEPER_IMAGE", "KEEPER_SERVICE_DIR", "KEEPER_SECRETS"} {
				if !strings.Contains(text, name) {
					t.Errorf("%s does not name %s", path, name)
				}
			}
		})
	}
}
