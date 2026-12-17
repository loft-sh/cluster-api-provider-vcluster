package helm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

func TestCommandsRunAsNamespaceUser(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	helmPath := filepath.Join(dir, "helm")
	script := "#!/bin/sh\necho \"$*\" >> " + calls + "\n"
	if err := os.WriteFile(helmPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	c := NewClientWithStreams(helmPath, clientcmdapi.NewConfig(), os.Stdout, os.Stderr)
	options := UpgradeOptions{Chart: "vcluster", Repo: "https://charts.example.com"}
	if err := c.Install("vc", "team-a", options); err != nil {
		t.Fatal(err)
	}
	if err := c.Upgrade("vc", "team-a", options); err != nil {
		t.Fatal(err)
	}
	if err := c.Rollback("vc", "team-a", "1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete("vc", "team-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exists("vc", "team-a"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 helm calls, got %d", len(lines))
	}
	for _, line := range lines {
		if !strings.Contains(line, "--kube-as-user capv-helm:team-a") {
			t.Errorf("helm call does not run as capv-helm:team-a: %s", line)
		}
	}
}
