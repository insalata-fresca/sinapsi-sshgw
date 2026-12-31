package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

func doctorArgs(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) == 2 && args[0] == "--ssh" && strings.TrimSpace(args[1]) != "" && !strings.HasPrefix(args[1], "-") {
		return args[1], nil
	}
	return "", errors.New("usage: sinapsi-sshgw doctor [--ssh <alias>]")
}

func diagnose(reg *registry.Registry, client *sshclient.Client, alias string) error {
	entries := reg.All()
	if alias != "" {
		entry, ok := reg.Get(alias)
		if !ok {
			return errors.New("configuration: unknown SSH alias, use an exact name from servers.json")
		}
		entries = []registry.ServerEntry{entry}
	}
	if len(entries) == 0 {
		return errors.New("configuration: add a server to the registry")
	}
	for _, entry := range entries {
		if strings.TrimSpace(entry.Host) == "" || strings.TrimSpace(entry.Username) == "" || entry.Port < 1 || entry.Port > 65535 {
			return fmt.Errorf("configuration for %q: supply a host, username and port in 1..65535", entry.Name)
		}
		if alias != "" {
			if err := client.Probe(context.Background(), entry); err != nil {
				return fmt.Errorf("server %q: %w", entry.Name, err)
			}
			fmt.Printf("server %q: SSH host pin verified and authenticated, no command sent\n", entry.Name)
			return nil
		}
		if err := client.CheckCredentials(entry); err != nil {
			return fmt.Errorf("server %q: %w", entry.Name, err)
		}
	}
	fmt.Println("offline checks passed, no SSH connection attempted")
	return nil
}
