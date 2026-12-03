package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"rproxy/internal/config"
	"rproxy/internal/service"

	"github.com/spf13/cobra"
)

// serviceManagerFactory is a seam for tests; production uses the platform
// service manager.
var serviceManagerFactory = service.New

type serviceCommonFlags struct {
	user     bool
	name     string
	nssmPath string
}

func newServiceCmd() *cobra.Command {
	common := &serviceCommonFlags{}
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Manage the rproxy system service",
		Long: "Manage rproxy as a system service.\n\n" +
			"Linux uses systemd; Windows uses nssm. The register command only\n" +
			"creates and controls the service definition; it does not copy the\n" +
			"binary or create a config file.",
	}
	cmd.PersistentFlags().BoolVar(&common.user, "user", false, "manage a per-user systemd service (Linux only)")
	cmd.PersistentFlags().StringVar(&common.name, "name", "rproxy", "service name")
	cmd.PersistentFlags().StringVar(&common.nssmPath, "nssm", "", "path to nssm.exe (Windows only)")
	cmd.AddCommand(
		newServiceRegisterCmd(common),
		newServiceUnregisterCmd(common),
		newServiceStatusCmd(common),
	)
	return cmd
}

func newServiceRegisterCmd(common *serviceCommonFlags) *cobra.Command {
	var (
		configPath string
		binaryPath string
		listen     string
		force      bool
		noStart    bool
		dryRun     bool
	)
	cmd := &cobra.Command{
		Use:     "register",
		Aliases: []string{"install"},
		Short:   "Register, enable, and start the rproxy service",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return registerService(cmd, common, configPath, binaryPath, listen, force, noStart, dryRun)
		},
	}
	cmd.Flags().StringVarP(&configPath, "config", "c", "", "config file (default: /etc/rproxy/config.toml, ~/.config/rproxy/config.toml with --user, or %ProgramData%\\rproxy\\config.toml on Windows)")
	cmd.Flags().StringVar(&binaryPath, "bin", "", "binary to run (default: current executable)")
	cmd.Flags().StringVar(&listen, "listen", service.DefaultListenAddr, "Web UI listen address")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing service definition with different settings")
	cmd.Flags().BoolVar(&noStart, "no-start", false, "enable but do not start the service")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the service definition and commands without changing anything")
	return cmd
}

func newServiceUnregisterCmd(common *serviceCommonFlags) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:     "unregister",
		Aliases: []string{"uninstall", "remove"},
		Short:   "Stop, disable, and remove the rproxy service",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return unregisterService(cmd, common, dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the commands without changing anything")
	return cmd
}

func newServiceStatusCmd(common *serviceCommonFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the rproxy service status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return statusService(cmd, common)
		},
	}
}

func serviceScope(user bool) service.Scope {
	if user {
		return service.ScopeUser
	}
	return service.ScopeSystem
}

func registerService(cmd *cobra.Command, common *serviceCommonFlags, configPath, binaryPath, listen string, force, noStart, dryRun bool) error {
	scope := serviceScope(common.user)
	if configPath == "" {
		p, err := service.DefaultConfigPath(scope)
		if err != nil {
			return err
		}
		configPath = p
	}
	cfgAbs, err := filepath.Abs(configPath)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	if _, err := config.Parse(cfgAbs); err != nil {
		return fmt.Errorf("config %s: %w", cfgAbs, err)
	}

	if binaryPath == "" {
		binaryPath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("locate rproxy executable: %w", err)
		}
	}
	binAbs, err := filepath.Abs(binaryPath)
	if err != nil {
		return fmt.Errorf("resolve binary path: %w", err)
	}

	mgr, err := serviceManagerFactory(service.ManagerOptions{NSSMPath: common.nssmPath})
	if err != nil {
		return err
	}
	res, err := mgr.Register(service.RegisterOptions{
		Target:     service.Target{Name: common.name, Scope: scope},
		Binary:     binAbs,
		Config:     cfgAbs,
		ListenAddr: listen,
		Force:      force,
		Start:      !noStart,
		DryRun:     dryRun,
	})
	if err != nil {
		return err
	}
	printRegisterResult(cmd.OutOrStdout(), res)
	return nil
}

func printRegisterResult(out io.Writer, res *service.RegisterResult) {
	if res.DryRun {
		fmt.Fprintf(out, "==> Dry run: %s service %s\n", res.Manager, res.Name)
		if res.UnitPath != "" {
			fmt.Fprintf(out, "  unit: %s\n", res.UnitPath)
		}
		if res.UnitContent != "" {
			fmt.Fprintf(out, "\n%s\n", res.UnitContent)
		}
		if len(res.Commands) > 0 {
			fmt.Fprintln(out, "  commands:")
			for _, c := range res.Commands {
				fmt.Fprintf(out, "    %s\n", c)
			}
		}
	} else {
		fmt.Fprintf(out, "==> Registered %s service %s\n", res.Manager, res.Name)
		if res.UnitPath != "" {
			fmt.Fprintf(out, "  unit:    %s\n", res.UnitPath)
		}
		fmt.Fprintf(out, "  binary:  %s\n", res.Binary)
		fmt.Fprintf(out, "  config:  %s\n", res.Config)
		fmt.Fprintf(out, "  enabled: %s\n", yesNo(res.Enabled))
		fmt.Fprintf(out, "  started: %s\n", yesNo(res.Started))
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(out, "  warning: %s\n", w)
	}
}

func unregisterService(cmd *cobra.Command, common *serviceCommonFlags, dryRun bool) error {
	scope := serviceScope(common.user)
	mgr, err := serviceManagerFactory(service.ManagerOptions{NSSMPath: common.nssmPath})
	if err != nil {
		return err
	}
	res, err := mgr.Unregister(service.UnregisterOptions{
		Target: service.Target{Name: common.name, Scope: scope},
		DryRun: dryRun,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if res.DryRun {
		fmt.Fprintf(out, "==> Dry run: %s service %s\n", res.Manager, res.Name)
		if res.UnitPath != "" {
			fmt.Fprintf(out, "  unit: %s\n", res.UnitPath)
		}
		for _, c := range res.Commands {
			fmt.Fprintf(out, "    %s\n", c)
		}
		return nil
	}
	if res.NotInstalled {
		fmt.Fprintf(out, "Service %s is not installed\n", res.Name)
		return nil
	}
	fmt.Fprintf(out, "==> Removed %s service %s\n", res.Manager, res.Name)
	if res.UnitPath != "" {
		fmt.Fprintf(out, "  unit:     %s\n", res.UnitPath)
	}
	fmt.Fprintf(out, "  stopped:  %s\n", yesNo(res.Stopped))
	fmt.Fprintf(out, "  disabled: %s\n", yesNo(res.Disabled))
	return nil
}

func statusService(cmd *cobra.Command, common *serviceCommonFlags) error {
	scope := serviceScope(common.user)
	mgr, err := serviceManagerFactory(service.ManagerOptions{NSSMPath: common.nssmPath})
	if err != nil {
		return err
	}
	st, err := mgr.Status(service.Target{Name: common.name, Scope: scope})
	if err != nil {
		return err
	}

	displayName := st.Name
	if st.Manager == "systemd" {
		displayName += ".service"
	}

	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Manager:  %s\n", st.Manager)
	fmt.Fprintf(out, "Service:  %s\n", displayName)
	if !st.Installed {
		fmt.Fprintln(out, "Status:   not installed")
		return nil
	}
	if st.UnitPath != "" {
		fmt.Fprintf(out, "Unit:     %s\n", st.UnitPath)
	}
	active := st.Active
	if st.SubState != "" {
		active += " (" + st.SubState + ")"
	}
	if strings.TrimSpace(active) == "" {
		active = "unknown"
	}
	fmt.Fprintf(out, "Status:   %s\n", active)
	if st.Enabled != "" {
		fmt.Fprintf(out, "Enabled:  %s\n", st.Enabled)
	}
	if st.MainPID != "" && st.MainPID != "0" {
		fmt.Fprintf(out, "Main PID: %s\n", st.MainPID)
	}
	return nil
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
