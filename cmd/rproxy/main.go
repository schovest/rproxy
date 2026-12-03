package main

import (
	"fmt"
	"os"
	"strings"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
	"rproxy/internal/ui"

	"github.com/spf13/cobra"
)

const defaultConfigFile = "config.toml"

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
	Args:              cobra.NoArgs,
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDefault(cmd)
	},
}

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Start the rproxy daemon, Web UI, or desktop GUI",
	Long: `Start rproxy.

Without flags, run a headless daemon controlled through the CLI/IPC protocol.
With --webui, also serve the built-in Web UI (and the IPC/pid control
endpoint). With --gui, open the native desktop window (desktop build only).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		gui, _ := cmd.Flags().GetBool("gui")
		webui, _ := cmd.Flags().GetBool("webui")
		listen, _ := cmd.Flags().GetString("listen")

		if gui && webui {
			return fmt.Errorf("--gui and --webui cannot be used together")
		}
		if listen != "" && !webui && !gui {
			return fmt.Errorf("--listen requires --webui or --gui")
		}
		if gui {
			return runGUI(configPath, cmd.Flags().Changed("config"), listen)
		}

		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}
		if cmd.Flags().Changed("control") {
			cfg.Server.ControlAddr = controlAddr
		}

		if webui {
			if listen == "" {
				listen = "localhost:9528"
			}
			return ui.NewApp(cfg, version, configPath).Run(true, listen)
		}

		d := daemon.New(cfg, configPath)
		if err := d.Start(); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}
		ctl, err := daemon.StartControl(d, cfg.Server.ControlAddr, cfg.Server.PidFile)
		if err != nil {
			d.Shutdown()
			return fmt.Errorf("start control: %w", err)
		}
		defer ctl.Close()

		d.WaitForSignal()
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

		rule := config.Rule{
			Name:       args[0],
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
			Proxy:      proxy,
		}
		rule.RewriteReferer = optionalBoolFlag(cmd, "rewrite-referer")
		rule.RewriteOrigin = optionalBoolFlag(cmd, "rewrite-origin")
		rule.RewriteLocation = optionalBoolFlag(cmd, "rewrite-location")
		rule.RewriteCookie = optionalBoolFlag(cmd, "rewrite-cookie")
		rule.ForwardWSHeaders = optionalBoolFlag(cmd, "forward-ws-headers")

		client := daemon.NewIPCClient(getControlAddr())
		return client.AddRule(rule)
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

		rule := config.Rule{
			Name:       newName,
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
			Proxy:      proxy,
		}
		rule.RewriteReferer = optionalBoolFlag(cmd, "rewrite-referer")
		rule.RewriteOrigin = optionalBoolFlag(cmd, "rewrite-origin")
		rule.RewriteLocation = optionalBoolFlag(cmd, "rewrite-location")
		rule.RewriteCookie = optionalBoolFlag(cmd, "rewrite-cookie")
		rule.ForwardWSHeaders = optionalBoolFlag(cmd, "forward-ws-headers")

		client := daemon.NewIPCClient(getControlAddr())
		return client.UpdateRule(args[0], rule)
	},
}

func init() {
	shortVer := formatShortVersion(version, commit)
	rootCmd.Long = shortVer + "\n\nA reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding."
	rootCmd.Version = shortVer
	rootCmd.SetVersionTemplate("{{.Version}}\n")

	rootCmd.AddCommand(
		runCmd,
		addCmd,
		removeCmd,
		listCmd,
		statusCmd,
		updateCmd,
		newServiceCmd(),
		versionCmd,
	)

	runCmd.Flags().StringVarP(&configPath, "config", "c", defaultConfigFile, "Config file path")
	runCmd.Flags().StringVar(&controlAddr, "control", "", "Control address override")
	runCmd.Flags().Bool("webui", false, "Also serve the built-in Web UI (with IPC control and pid file)")
	runCmd.Flags().String("listen", "", "Web UI listen address (default localhost:9528)")
	runCmd.Flags().Bool("gui", false, "Start the native desktop GUI (desktop build only)")

	addCmd.Flags().String("local", "", "Local listen address (required)")
	addCmd.Flags().String("remote", "", "Remote target address")
	addCmd.Flags().String("upstream", "", "Upstream URL (for http/ws, e.g. https://google.com)")
	addCmd.Flags().String("proto", "tcp", "Protocol: tcp, udp, http, ws")
	addCmd.Flags().String("proxy", "", "Proxy: empty=global, direct=no proxy, socks5://host:port=custom")
	addCmd.Flags().Bool("rewrite-referer", true, "Rewrite Referer to the upstream origin")
	addCmd.Flags().Bool("rewrite-origin", true, "Rewrite Origin to the upstream origin")
	addCmd.Flags().Bool("rewrite-location", true, "Rewrite upstream Location headers to the proxy origin")
	addCmd.Flags().Bool("rewrite-cookie", true, "Rewrite Set-Cookie Domain/Secure for the proxy origin")
	addCmd.Flags().Bool("forward-ws-headers", true, "Forward WebSocket handshake headers")
	addCmd.MarkFlagRequired("local")

	updateCmd.Flags().String("local", "", "Local listen address")
	updateCmd.Flags().String("remote", "", "Remote target address")
	updateCmd.Flags().String("upstream", "", "Upstream URL (for http/ws)")
	updateCmd.Flags().String("proto", "", "Protocol: tcp, udp, http, ws")
	updateCmd.Flags().String("new-name", "", "New rule name (defaults to original)")
	updateCmd.Flags().String("proxy", "", "Proxy: empty=global, direct=no proxy, socks5://host:port=custom")
	updateCmd.Flags().Bool("rewrite-referer", true, "Rewrite Referer (only when explicitly set)")
	updateCmd.Flags().Bool("rewrite-origin", true, "Rewrite Origin (only when explicitly set)")
	updateCmd.Flags().Bool("rewrite-location", true, "Rewrite upstream Location headers (only when explicitly set)")
	updateCmd.Flags().Bool("rewrite-cookie", true, "Rewrite Set-Cookie Domain/Secure (only when explicitly set)")
	updateCmd.Flags().Bool("forward-ws-headers", true, "Forward WebSocket handshake headers (only when explicitly set)")
}

// optionalBoolFlag returns the flag value only when the user explicitly set
// it. Omitted values stay nil so AddRule defaults to true and UpdateRule
// inherits the previous rule's values.
func optionalBoolFlag(cmd *cobra.Command, name string) *bool {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	v, _ := cmd.Flags().GetBool(name)
	return &v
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
