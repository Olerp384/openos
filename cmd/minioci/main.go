package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"minioci/internal/log"
	"minioci/internal/oci"
	runtimepkg "minioci/internal/runtime"
	"minioci/internal/state"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "minioci: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	global := flag.NewFlagSet("minioci", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	root := global.String("root", "/run/minioci", "runtime root directory")
	cgroupRoot := global.String("cgroup-root", "/sys/fs/cgroup", "cgroup v2 root/delegated subtree")
	logLevel := global.String("log-level", "info", "log level (error|warn|info|debug)")
	if err := global.Parse(args); err != nil {
		return err
	}
	if global.NArg() == 0 {
		printUsage()
		return fmt.Errorf("missing command")
	}

	logger := log.New(log.ParseLevel(*logLevel))
	rt, err := runtimepkg.New(runtimepkg.Config{
		Root:       *root,
		CgroupRoot: *cgroupRoot,
		Logger:     logger,
	})
	if err != nil {
		return err
	}

	cmd := global.Arg(0)
	cmdArgs := global.Args()[1:]

	switch cmd {
	case "create":
		return runCreate(ctx, rt, cmdArgs)
	case "start":
		return runStart(ctx, rt, cmdArgs)
	case "run":
		return runRun(ctx, rt, cmdArgs)
	case "state":
		return runState(ctx, rt, cmdArgs)
	case "kill":
		return runKill(ctx, rt, cmdArgs)
	case "delete":
		return runDelete(ctx, rt, cmdArgs)
	case "exec":
		return runExec(ctx, rt, cmdArgs)
	case "spec":
		return runSpec(cmdArgs)
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func runCreate(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bundle := fs.String("bundle", ".", "path to OCI bundle")
	rootfs := fs.String("rootfs", "", "override rootfs path relative to bundle")
	defaultRootless := os.Geteuid() != 0
	rootless := fs.Bool("rootless", defaultRootless, "force rootless mode")
	systemdScope := fs.Bool("systemd-scope", false, "create a transient systemd scope for the container")
	systemdUser := fs.Bool("systemd-user", false, "use the per-user systemd instance with --systemd-scope")
	systemdUnit := fs.String("systemd-unit", "", "custom systemd unit name (implies --systemd-scope)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("container id required")
	}
	return rt.Create(ctx, runtimepkg.CreateOpts{
		ID:           fs.Arg(0),
		BundlePath:   *bundle,
		RootfsPath:   *rootfs,
		Rootless:     *rootless,
		SystemdScope: *systemdScope || *systemdUser || (*systemdUnit != ""),
		SystemdUser:  *systemdUser,
		SystemdUnit:  *systemdUnit,
	})
}

func runStart(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("container id required")
	}
	return rt.Start(ctx, args[0])
}

func runRun(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bundle := fs.String("bundle", ".", "path to OCI bundle")
	rootfs := fs.String("rootfs", "", "override rootfs path relative to bundle")
	defaultRootless := os.Geteuid() != 0
	rootless := fs.Bool("rootless", defaultRootless, "force rootless mode")
	systemdScope := fs.Bool("systemd-scope", false, "create a transient systemd scope for the container")
	systemdUser := fs.Bool("systemd-user", false, "use the per-user systemd instance with --systemd-scope")
	systemdUnit := fs.String("systemd-unit", "", "custom systemd unit name (implies --systemd-scope)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("container id required")
	}
	return rt.Run(ctx, runtimepkg.CreateOpts{
		ID:           fs.Arg(0),
		BundlePath:   *bundle,
		RootfsPath:   *rootfs,
		Rootless:     *rootless,
		SystemdScope: *systemdScope || *systemdUser || (*systemdUnit != ""),
		SystemdUser:  *systemdUser,
		SystemdUnit:  *systemdUnit,
	})
}

func runState(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("container id required")
	}
	st, err := rt.State(ctx, args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return err
	}
	payload := state.ToOCIState(st)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func runKill(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	fs := flag.NewFlagSet("kill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sig := fs.String("signal", "TERM", "signal to send")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("container id required")
	}
	signalValue, err := parseSignal(*sig)
	if err != nil {
		return err
	}
	return rt.Kill(ctx, fs.Arg(0), signalValue)
}

func runDelete(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("container id required")
	}
	return rt.Delete(ctx, args[0])
}

func runExec(ctx context.Context, rt runtimepkg.Runtime, args []string) error {
	fs := flag.NewFlagSet("exec", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return fmt.Errorf("exec requires: <container-id> <command> [args...]")
	}
	id := fs.Arg(0)
	cmdArgs := fs.Args()[1:]
	return rt.Exec(ctx, id, runtimepkg.ExecOpts{
		Args: cmdArgs,
	})
}

func runSpec(args []string) error {
	fs := flag.NewFlagSet("spec", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bundle := fs.String("bundle", ".", "path to OCI bundle")
	rootfs := fs.String("rootfs", "rootfs", "rootfs directory relative to bundle")
	force := fs.Bool("force", false, "overwrite existing config.json if present")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *bundle == "" {
		return fmt.Errorf("spec: bundle path is required")
	}
	if err := os.MkdirAll(*bundle, 0o755); err != nil {
		return fmt.Errorf("spec: create bundle dir: %w", err)
	}
	rootfsPath := filepath.Join(*bundle, *rootfs)
	if err := os.MkdirAll(rootfsPath, 0o755); err != nil {
		return fmt.Errorf("spec: create rootfs dir: %w", err)
	}
	cfgPath := filepath.Join(*bundle, "config.json")
	if !*force {
		if _, err := os.Stat(cfgPath); err == nil {
			return fmt.Errorf("spec: %s already exists (use --force to overwrite)", cfgPath)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("spec: stat config: %w", err)
		}
	}
	cfg := defaultSpecConfig(*rootfs)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("spec: marshal config: %w", err)
	}
	if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
		return fmt.Errorf("spec: write config: %w", err)
	}
	return nil
}

func parseSignal(raw string) (syscall.Signal, error) {
	upper := strings.ToUpper(strings.TrimPrefix(raw, "SIG"))
	switch upper {
	case "HUP":
		return syscall.SIGHUP, nil
	case "INT":
		return syscall.SIGINT, nil
	case "TERM":
		return syscall.SIGTERM, nil
	case "KILL":
		return syscall.SIGKILL, nil
	case "QUIT":
		return syscall.SIGQUIT, nil
	case "USR1":
		return syscall.SIGUSR1, nil
	case "USR2":
		return syscall.SIGUSR2, nil
	}
	var num int
	if _, err := fmt.Sscanf(upper, "%d", &num); err == nil {
		return syscall.Signal(num), nil
	}
	return 0, fmt.Errorf("unknown signal %q", raw)
}

func printUsage() {
	fmt.Fprintf(os.Stderr, "minioci [--root dir] [--log-level lvl] <command> [options]\n")
	fmt.Fprintf(os.Stderr, "commands: create, start, run, state, kill, delete, exec, spec\n")
}

func defaultSpecConfig(rootfs string) *oci.Config {
	defaultCaps := []string{
		"CAP_CHOWN",
		"CAP_DAC_OVERRIDE",
		"CAP_FSETID",
		"CAP_FOWNER",
		"CAP_MKNOD",
		"CAP_NET_RAW",
		"CAP_SETGID",
		"CAP_SETUID",
		"CAP_SETPCAP",
		"CAP_NET_BIND_SERVICE",
		"CAP_SYS_CHROOT",
		"CAP_KILL",
		"CAP_AUDIT_WRITE",
	}
	caps := &oci.ProcessCapabilities{
		Bounding:    defaultCaps,
		Effective:   defaultCaps,
		Inheritable: defaultCaps,
		Permitted:   defaultCaps,
		Ambient:     defaultCaps,
	}
	linuxNamespaces := []oci.LinuxNamespace{
		{Type: "mount"},
		{Type: "pid"},
		{Type: "network"},
		{Type: "ipc"},
		{Type: "uts"},
		{Type: "cgroup"},
	}
	return &oci.Config{
		Version: "1.0.2",
		Process: &oci.Process{
			Args: []string{"/bin/sh"},
			Env: []string{
				"PATH=/bin:/sbin:/usr/bin:/usr/sbin",
				"TERM=xterm",
			},
			Cwd: "/",
			User: oci.User{
				UID:            0,
				GID:            0,
				AdditionalGids: []uint32{0},
			},
			Capabilities:    caps,
			NoNewPrivileges: false,
		},
		Root: &oci.Root{
			Path:     rootfs,
			Readonly: false,
		},
		Linux: &oci.Linux{
			Namespaces: linuxNamespaces,
		},
		Annotations: map[string]string{
			"org.opencontainers.image.author": "minioci",
		},
	}
}
