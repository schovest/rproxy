package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"rproxy/internal/config"
	"rproxy/internal/daemon"

	"github.com/spf13/cobra"
)

var (
	configPath  string
	controlAddr string
	version     = "dev"
	commit      = "unknown"
	buildDate   = "unknown"
)

var rootCmd = &cobra.Command{
	Use:               "rproxy",
	Short:             "A reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Start the rproxy daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}

		// Override control addr if flag set
		if controlAddr != "127.0.0.1:9527" && controlAddr != "" {
			cfg.Server.ControlAddr = controlAddr
		}

		d := daemon.New(cfg, configPath)
		if err := d.Start(); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}

		ipc := daemon.NewIPCServer(d)
		if err := ipc.Listen(cfg.Server.ControlAddr); err != nil {
			return fmt.Errorf("start ipc: %w", err)
		}

		// Write pid file for CLI discovery
		if cfg.Server.PidFile != "" {
			dir := filepath.Dir(cfg.Server.PidFile)
			os.MkdirAll(dir, 0755)
			content := fmt.Sprintf("%d\n%s\n", os.Getpid(), cfg.Server.ControlAddr)
			os.WriteFile(cfg.Server.PidFile, []byte(content), 0644)
			defer os.Remove(cfg.Server.PidFile)
		}

		d.WaitForSignal()
		ipc.Close()
		return nil
	},
}

var addCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		local, _ := cmd.Flags().GetString("local")
		remote, _ := cmd.Flags().GetString("remote")
		proto, _ := cmd.Flags().GetString("proto")
		upstream, _ := cmd.Flags().GetString("upstream")
		proxy, _ := cmd.Flags().GetString("proxy")

		client := daemon.NewIPCClient(getControlAddr())
		return client.AddRule(config.Rule{
			Name:       args[0],
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
			Proxy:      proxy,
		})
	},
}

var removeCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		return client.RemoveRule(args[0])
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all forwarding rules",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		rules, err := client.ListRules()
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			fmt.Println("No rules configured")
			return nil
		}
		for _, r := range rules {
			dest := r.RemoteAddr
			if dest == "" {
				dest = r.Upstream
			}
			p := r.Proxy
			if p == "" {
				p = "(global)"
			}
			fmt.Printf("%-20s %-24s -> %-32s %-8s proxy=%s\n",
				r.Name, r.LocalAddr, dest, r.Protocol, p)
		}
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show daemon status",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		status, err := client.Status()
		if err != nil {
			return err
		}
		fmt.Printf("Uptime:      %s\n", status.Uptime)
		fmt.Printf("Rules:       %d\n", status.RuleCount)
		fmt.Printf("Connections: %d\n", status.Connections)
		if len(status.Rules) > 0 {
			fmt.Println("\nActive rules:")
			for _, r := range status.Rules {
				dest := r.RemoteAddr
				if dest == "" {
					dest = r.Upstream
				}
				fmt.Printf("  %-20s %-24s -> %-32s %s conns=%d\n",
					r.Name, r.LocalAddr, dest, r.Protocol, r.ConnCount)
			}
		}
		return nil
	},
}

var updateCmd = &cobra.Command{
	Use:   "update <name>",
	Short: "Update a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		local, _ := cmd.Flags().GetString("local")
		remote, _ := cmd.Flags().GetString("remote")
		proto, _ := cmd.Flags().GetString("proto")
		upstream, _ := cmd.Flags().GetString("upstream")
		newName, _ := cmd.Flags().GetString("new-name")
		proxy, _ := cmd.Flags().GetString("proxy")

		client := daemon.NewIPCClient(getControlAddr())
		return client.UpdateRule(args[0], config.Rule{
			Name:       newName,
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
			Proxy:      proxy,
		})
	},
}

func init() {
	shortVer := formatShortVersion(version, commit)
	rootCmd.Long = shortVer + "\n\nA reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding."
	rootCmd.Version = shortVer
	rootCmd.SetVersionTemplate("{{.Version}}\n")

	rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd, updateCmd, versionCmd)

	runCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	runCmd.Flags().StringVar(&controlAddr, "control", "", "Control address override")

	addCmd.Flags().String("local", "", "Local listen address (required)")
	addCmd.Flags().String("remote", "", "Remote target address")
	addCmd.Flags().String("upstream", "", "Upstream URL (for http/ws, e.g. https://google.com)")
	addCmd.Flags().String("proto", "tcp", "Protocol: tcp, udp, http, ws")
	addCmd.Flags().String("proxy", "", "Proxy: empty=global, direct=no proxy, socks5://host:port=custom")
	addCmd.MarkFlagRequired("local")

	updateCmd.Flags().String("local", "", "Local listen address")
	updateCmd.Flags().String("remote", "", "Remote target address")
	updateCmd.Flags().String("upstream", "", "Upstream URL (for http/ws)")
	updateCmd.Flags().String("proto", "", "Protocol: tcp, udp, http, ws")
	updateCmd.Flags().String("new-name", "", "New rule name (defaults to original)")
	updateCmd.Flags().String("proxy", "", "Proxy: empty=global, direct=no proxy, socks5://host:port=custom")
}

func getControlAddr() string {
	// Try reading pid file first
	pidFiles := []string{"/tmp/rproxy.pid", os.TempDir() + "/rproxy.pid"}
	for _, f := range pidFiles {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) >= 2 {
			return lines[1]
		}
	}
	return "127.0.0.1:9527"
}
