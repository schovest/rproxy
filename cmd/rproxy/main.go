package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"rproxy/internal/config"
	"rproxy/internal/daemon"

	"github.com/spf13/cobra"
)

var (
	configPath  string
	foreground  bool
	controlAddr string
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:               "rproxy",
	Short:             "A reverse proxy tool for TCP and UDP forwarding",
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

		d := daemon.New(cfg)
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

		fmt.Printf("rproxy daemon started, control: %s\n", cfg.Server.ControlAddr)

		if foreground {
			d.WaitForSignal()
			ipc.Close()
			return nil
		}

		// Background: start signal handler
		go func() {
			d.WaitForSignal()
			ipc.Close()
			os.Exit(0)
		}()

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
		mode, _ := cmd.Flags().GetString("mode")

		client := daemon.NewIPCClient(getControlAddr())
		return client.AddRule(config.Rule{
			Name:       args[0],
			LocalAddr:  local,
			RemoteAddr: remote,
			Protocol:   proto,
			Mode:       mode,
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
			fmt.Printf("%-20s %-24s -> %-24s %s/%s\n",
				r.Name, r.LocalAddr, r.RemoteAddr,
				r.Protocol, r.Mode)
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
				fmt.Printf("  %-20s %-24s -> %-24s %s/%s conns=%d\n",
					r.Name, r.LocalAddr, r.RemoteAddr,
					r.Protocol, r.Mode, r.ConnCount)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd)

	runCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	runCmd.Flags().BoolVarP(&foreground, "foreground", "f", false, "Run in foreground")
	runCmd.Flags().StringVar(&controlAddr, "control", "", "Control address override")

	addCmd.Flags().String("local", "", "Local listen address (required)")
	addCmd.Flags().String("remote", "", "Remote target address (required)")
	addCmd.Flags().String("proto", "tcp", "Protocol: tcp or udp")
	addCmd.Flags().String("mode", "", "Forward mode: ip or domain (auto-detect if empty)")
	addCmd.MarkFlagRequired("local")
	addCmd.MarkFlagRequired("remote")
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
