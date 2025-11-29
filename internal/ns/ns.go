package ns

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"

	"minioci/internal/log"
	"minioci/internal/oci"
	"minioci/internal/seccomp"
	"minioci/internal/state"
)

// NamespaceConfig declares which namespaces необходимо создать для процесса контейнера.
type NamespaceConfig struct {
	Mount  bool
	PID    bool
	Net    bool
	IPC    bool
	UTS    bool
	Cgroup bool
}

// SpawnOptions описывает параметры запуска init-процесса контейнера.
type SpawnOptions struct {
	RootfsPath     string
	UseUserNS      bool
	UIDMap         []oci.LinuxIDMapping
	GIDMap         []oci.LinuxIDMapping
	Namespaces     NamespaceConfig
	Logger         *log.Logger
	SeccompProfile *seccomp.Profile
}

// SpawnContainerProcess запускает init-процесс контейнера с помощью ForkExec и настройки
// Cloneflags/UID-GID mappings через SysProcAttr. Богатая поддержка namespaces и seccomp будет
// добавлена позже, сейчас используется chroot+clone без явного clone3.
func SpawnContainerProcess(cfg *oci.Config, st *state.State, opts SpawnOptions) (int, error) {
	if cfg == nil || cfg.Process == nil {
		return 0, fmt.Errorf("ns: отсутствует конфигурация процесса")
	}
	if len(cfg.Process.Args) == 0 {
		return 0, fmt.Errorf("ns: не заданы аргументы процесса")
	}
	rootfs := opts.RootfsPath
	if rootfs == "" && st != nil {
		rootfs = st.RootfsPath
	}
	if rootfs != "" && !filepath.IsAbs(rootfs) {
		abs, err := filepath.Abs(rootfs)
		if err != nil {
			return 0, fmt.Errorf("ns: определить абсолютный путь rootfs: %w", err)
		}
		rootfs = abs
	}

	argv := append([]string{}, cfg.Process.Args...)
	env := cfg.Process.Env
	if len(env) == 0 {
		env = os.Environ()
	}
	cwd := cfg.Process.Cwd
	if cwd == "" {
		cwd = "/"
	}

	sysAttr := &syscall.SysProcAttr{Cloneflags: opts.Namespaces.cloneFlags()}
	if opts.UseUserNS {
		sysAttr.Cloneflags |= unix.CLONE_NEWUSER
		sysAttr.UidMappings = convertIDMappings(opts.UIDMap)
		sysAttr.GidMappings = convertIDMappings(opts.GIDMap)
		if len(sysAttr.GidMappings) > 0 {
			sysAttr.GidMappingsEnableSetgroups = false
		}
	}
	if rootfs != "" {
		sysAttr.Chroot = rootfs
	}
	cred := &syscall.Credential{
		Uid: cfg.Process.User.UID,
		Gid: cfg.Process.User.GID,
	}
	if len(cfg.Process.User.AdditionalGids) > 0 {
		cred.Groups = cfg.Process.User.AdditionalGids
	}
	sysAttr.Credential = cred

	procAttr := &syscall.ProcAttr{
		Dir:   cwd,
		Env:   env,
		Files: []uintptr{os.Stdin.Fd(), os.Stdout.Fd(), os.Stderr.Fd()},
		Sys:   sysAttr,
	}

	if opts.Logger != nil {
		opts.Logger.Debugf("ns: запускаем процесс %v в %s", argv, rootfs)
		if opts.SeccompProfile != nil {
			opts.Logger.Warnf("ns: seccomp профиль пока не применяется")
		}
	}

	pid, err := syscall.ForkExec(argv[0], argv, procAttr)
	if err != nil {
		return 0, fmt.Errorf("ns: fork/exec: %w", err)
	}
	return pid, nil
}

func (nc NamespaceConfig) cloneFlags() uintptr {
	var flags uintptr
	if nc.Mount {
		flags |= unix.CLONE_NEWNS
	}
	if nc.PID {
		flags |= unix.CLONE_NEWPID
	}
	if nc.Net {
		flags |= unix.CLONE_NEWNET
	}
	if nc.IPC {
		flags |= unix.CLONE_NEWIPC
	}
	if nc.UTS {
		flags |= unix.CLONE_NEWUTS
	}
	if nc.Cgroup {
		flags |= unix.CLONE_NEWCGROUP
	}
	return flags
}

func convertIDMappings(in []oci.LinuxIDMapping) []syscall.SysProcIDMap {
	if len(in) == 0 {
		return nil
	}
	out := make([]syscall.SysProcIDMap, 0, len(in))
	for _, m := range in {
		out = append(out, syscall.SysProcIDMap{
			ContainerID: int(m.ContainerID),
			HostID:      int(m.HostID),
			Size:        int(m.Size),
		})
	}
	return out
}
