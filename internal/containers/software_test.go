package containers

import "testing"

func TestSoftwareOf(t *testing.T) {
	for image, want := range map[string]Software{
		"postgres:14.0-alpine":            {"Bitnami", "postgresql", "14.0", "14.0-alpine"},
		"postgres:9.4":                    {"Bitnami", "postgresql", "", "9.4"},
		"docker.io/library/postgres:15":   {"Bitnami", "postgresql", "", "15"},
		"nginx":                           {"Bitnami", "nginx", "", ""},
		"registry:5000/nginx:1.13.0":      {"Bitnami", "nginx", "1.13.0", "1.13.0"},
		"traefik:v2.2.0":                  {"Go", "github.com/traefik/traefik/v2", "2.2.0", "v2.2.0"},
		"java:8-jdk-alpine":               {"Bitnami", "java", "", "8-jdk-alpine"},
		"dockersamples/visualizer:stable": {"", "", "", "stable"},
		"mysql:8.0.20":                    {"", "", "", "8.0.20"},
	} {
		if got := SoftwareOf(image); got != want {
			t.Errorf("SoftwareOf(%s) = %+v", image, got)
		}
	}
}
