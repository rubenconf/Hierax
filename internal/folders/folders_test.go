package folders

import "testing"

func TestSkip(t *testing.T) {
	for folder, want := range map[string]bool{
		"out": true, "app/build": true, "packages/x/dist": true, "a/node_modules": true, "src/node_modules": true, "storage": true, "target": true,
		"src/main/java/x/application/port/out": false, "internal/build": false, "modules/storage": false, "src": false, "app": false,
	} {
		if Skip(folder) != want {
			t.Errorf("Skip(%s) = %v", folder, !want)
		}
	}
}
