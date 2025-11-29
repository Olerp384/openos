package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"minioci/internal/cgroups"
	"minioci/internal/log"
	"minioci/internal/ns"
	"minioci/internal/oci"
	"minioci/internal/seccomp"
	"minioci/internal/selinux"
	"minioci/internal/state"
	"minioci/internal/systemd"
)

const (
	defaultRoot             = "/run/minioci"
	defaultCgroupRoot       = "/sys/fs/cgroup"
	internalRootlessKey     = "minioci.rootless"
	internalCgroupKey       = "minioci.cgroup"
	internalSystemdScopeKey = "minioci.systemd.scope"
	internalSystemdUserKey  = "minioci.systemd.user"
	internalSystemdUnitKey  = "minioci.systemd.unit"
)

// ErrContainerExists indicates a container with the requested ID already exists.
var ErrContainerExists = errors.New("container already exists")

// ErrNotFound is returned when the container is not known to the state store.
var ErrNotFound = errors.New("unknown container")

// ErrInvalidState is returned when an operation is not valid in the current state.
var ErrInvalidState = errors.New("invalid container state")

// Runtime describes the container lifecycle operations supported by minioci.
type Runtime interface {
	Create(ctx context.Context, opts CreateOpts) error
	Start(ctx context.Context, id string) error
	Run(ctx context.Context, opts CreateOpts) error
	State(ctx context.Context, id string) (*state.State, error)
	Kill(ctx context.Context, id string, sig syscall.Signal) error
	Delete(ctx context.Context, id string) error
	Exec(ctx context.Context, id string, opts ExecOpts) error
}

// CreateOpts describes parameters for creating a container.
type CreateOpts struct {
	ID           string
	BundlePath   string
	RootfsPath   string
	Rootless     bool
	SystemdScope bool
	SystemdUser  bool
	SystemdUnit  string
}

// ExecOpts describes parameters for running an additional process inside a running container.
type ExecOpts struct {
	Args []string
	Env  []string
	Cwd  string
}

// Config configures a Runtime implementation.
type Config struct {
	Root       string
	CgroupRoot string
	Logger     *log.Logger
}

// RuntimeImpl implements the Runtime interface.
type RuntimeImpl struct {
	cfg    Config
	store  *state.Manager
	logger *log.Logger
	cgMgr  *cgroups.Manager
}

var _ Runtime = (*RuntimeImpl)(nil)

// New creates a Runtime bound to the provided configuration root.
func New(cfg Config) (Runtime, error) {
	if cfg.Root == "" {
		cfg.Root = defaultRoot
	}
	if cfg.CgroupRoot == "" {
		cfg.CgroupRoot = defaultCgroupRoot
	}
	store := state.NewManager(filepath.Join(cfg.Root, "state"))
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(log.LevelInfo)
	}
	cgMgr, err := cgroups.NewManager(cfg.CgroupRoot)
	if err != nil {
		return nil, err
	}
	return &RuntimeImpl{cfg: cfg, store: store, logger: logger, cgMgr: cgMgr}, nil
}

// Create performs the OCI create step without starting the workload. Namespace/cgroup wiring will
// be completed during Start/Run once we spawn the init task.
func (r *RuntimeImpl) Create(ctx context.Context, opts CreateOpts) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.ID == "" {
		return fmt.Errorf("runtime: container id is required")
	}
	if opts.BundlePath == "" {
		return fmt.Errorf("runtime: bundle path is required")
	}
	if _, err := os.Stat(opts.BundlePath); err != nil {
		return fmt.Errorf("runtime: bundle: %w", err)
	}

	if _, err := r.store.Load(opts.ID); err == nil {
		return ErrContainerExists
	} else if !errors.Is(err, state.ErrNotFound) {
		return err
	}

	cfgPath := filepath.Join(opts.BundlePath, "config.json")
	spec, err := oci.LoadConfig(cfgPath)
	if err != nil {
		return err
	}

	var seccompCfg *oci.LinuxSeccomp
	if spec.Linux != nil {
		seccompCfg = spec.Linux.Seccomp
	}
	if err := seccomp.Validate(seccompCfg); err != nil {
		return err
	}

	selMgr := selinux.NewManager(spec.Process.SelinuxLabel, r.logger)
	if err := selMgr.Reserve(); err != nil {
		return err
	}

	rootfsPath := opts.RootfsPath
	if rootfsPath == "" && spec.Root != nil {
		rootfsPath = spec.Root.Path
	}
	if rootfsPath == "" {
		return fmt.Errorf("runtime: rootfs path is required")
	}
	if !filepath.IsAbs(rootfsPath) {
		rootfsPath = filepath.Join(opts.BundlePath, rootfsPath)
	}

	annotations := cloneAnnotations(spec.Annotations)
	annotations[internalRootlessKey] = strconv.FormatBool(opts.Rootless)
	if opts.SystemdScope {
		annotations[internalSystemdScopeKey] = "true"
		annotations[internalSystemdUserKey] = strconv.FormatBool(opts.SystemdUser)
		if opts.SystemdUnit != "" {
			annotations[internalSystemdUnitKey] = opts.SystemdUnit
		}
	}

	st := &state.State{
		ID:         opts.ID,
		BundlePath: opts.BundlePath,
		RootfsPath: rootfsPath,
		Status:     state.StatusCreated,
		Data:       annotations,
	}
	return r.store.Save(st)
}

// Start launches the container init process and updates state tracking.
func (r *RuntimeImpl) Start(ctx context.Context, id string) error {
	st, err := r.store.Load(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if st.Status == state.StatusRunning {
		return nil
	}
	if st.Status != state.StatusCreated {
		return ErrInvalidState
	}

	spec, err := oci.LoadConfig(filepath.Join(st.BundlePath, "config.json"))
	if err != nil {
		return err
	}

	if err := prepareRootfs(st.RootfsPath); err != nil {
		return err
	}

	cg, err := r.cgMgr.CreateContainerCgroup(id, spec)
	if err != nil {
		return err
	}
	cleanupCgroup := true
	defer func() {
		if cleanupCgroup {
			_ = cg.Delete()
		}
	}()
	if st.Data == nil {
		st.Data = make(map[string]string)
	}
	st.Data[internalCgroupKey] = cg.Path()

	var secProfile *seccomp.Profile
	if spec.Linux != nil {
		secProfile, err = seccomp.LoadProfile(spec.Linux.Seccomp)
	} else {
		secProfile, err = seccomp.LoadProfile(nil)
	}
	if err != nil {
		return err
	}

	spawnOpts := r.buildSpawnOptions(spec, st)
	spawnOpts.SeccompProfile = secProfile
	pid, err := ns.SpawnContainerProcess(spec, st, spawnOpts)
	if err != nil {
		return err
	}
	if err := cg.AddProcess(pid); err != nil {
		return fmt.Errorf("runtime: join cgroup: %w", err)
	}

	cleanupCgroup = false
	r.attachSystemdScope(ctx, st, pid)
	st.PID = pid
	st.Status = state.StatusRunning
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.store.Save(st)
}

// Run is a convenience helper that creates then starts the container.
func (r *RuntimeImpl) Run(ctx context.Context, opts CreateOpts) error {
	if err := r.Create(ctx, opts); err != nil {
		return err
	}
	return r.Start(ctx, opts.ID)
}

// State retrieves the stored metadata for a container.
func (r *RuntimeImpl) State(_ context.Context, id string) (*state.State, error) {
	st, err := r.store.Load(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return st, nil
}

// Kill sends a signal to the recorded PID (if any) and marks the container as stopped.
func (r *RuntimeImpl) Kill(ctx context.Context, id string, sig syscall.Signal) error {
	st, err := r.store.Load(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if st.PID > 0 {
		if err := syscall.Kill(st.PID, sig); err != nil && !errors.Is(err, os.ErrProcessDone) && err != syscall.ESRCH {
			return fmt.Errorf("kill: %w", err)
		}
	}
	st.Status = state.StatusStopped
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.store.Save(st)
}

// Delete removes container state once it has stopped.
func (r *RuntimeImpl) Delete(_ context.Context, id string) error {
	st, err := r.store.Load(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if st.Status == state.StatusRunning {
		return ErrInvalidState
	}
	cleanupRootfs(st.RootfsPath)
	if path := st.Data[internalCgroupKey]; path != "" {
		_ = cgroups.FromPath(path).Delete()
	} else if r.cgMgr != nil {
		if cg := r.cgMgr.Container(id); cg != nil {
			_ = cg.Delete()
		}
	}
	return r.store.Delete(id)
}

// Exec launches an additional process inside an already running container by entering its namespaces.
func (r *RuntimeImpl) Exec(ctx context.Context, id string, opts ExecOpts) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(opts.Args) == 0 {
		return fmt.Errorf("runtime: exec requires at least one argument")
	}
	st, err := r.store.Load(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if st.Status != state.StatusRunning {
		return ErrInvalidState
	}
	if st.PID <= 0 {
		return fmt.Errorf("runtime: container %s does not have an init pid", id)
	}
	spec, err := oci.LoadConfig(filepath.Join(st.BundlePath, "config.json"))
	if err != nil {
		return err
	}
	if spec.Process == nil {
		return fmt.Errorf("runtime: container %s missing process specification", id)
	}
	env := opts.Env
	if len(env) == 0 {
		env = spec.Process.Env
	}
	if len(env) == 0 {
		env = os.Environ()
	}
	cwd := opts.Cwd
	if cwd == "" {
		cwd = spec.Process.Cwd
	}
	if cwd == "" {
		cwd = "/"
	}
	chrootPath, err := exec.LookPath("chroot")
	if err != nil {
		return fmt.Errorf("runtime: exec requires chroot binary: %w", err)
	}
	args := buildExecArgs(st, cwd, chrootPath, spec.Process.User, opts.Args)
	if r.logger != nil {
		r.logger.Debugf("exec nsenter args for %s: %v", id, args)
	}
	cmd := exec.CommandContext(ctx, "nsenter", args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("runtime: exec command: %w", err)
	}
	return nil
}

// List exposes all known containers.
func (r *RuntimeImpl) List(_ context.Context) ([]state.State, error) {
	return r.store.List()
}

func buildExecArgs(st *state.State, cwd, chrootBin string, user oci.User, payload []string) []string {
	pidStr := strconv.Itoa(st.PID)
	nsArgs := []string{
		"-t", pidStr,
		"-m", "-p", "-n", "-i", "-u", "-C",
	}
	hostCwd := filepath.Join(st.RootfsPath, strings.TrimPrefix(cwd, "/"))
	if cwd != "" {
		nsArgs = append(nsArgs, fmt.Sprintf("--wd=%s", hostCwd))
	}
	nsArgs = append(nsArgs,
		"--setuid", strconv.FormatUint(uint64(user.UID), 10),
		"--setgid", strconv.FormatUint(uint64(user.GID), 10),
	)
	nsArgs = append(nsArgs, "--", chrootBin, st.RootfsPath)
	nsArgs = append(nsArgs, payload...)
	return nsArgs
}

func prepareRootfs(rootfs string) error {
	if rootfs == "" {
		return fmt.Errorf("runtime: rootfs path is empty")
	}
	if err := makeMountPrivate(rootfs); err != nil {
		return err
	}
	if err := ensureProcMount(rootfs); err != nil {
		return err
	}
	if err := ensureDeviceNodes(filepath.Join(rootfs, "dev")); err != nil {
		return err
	}
	return nil
}

func ensureProcMount(rootfs string) error {
	target := filepath.Join(rootfs, "proc")
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("rootfs: prepare proc dir: %w", err)
	}
	flags := uintptr(unix.MS_NOSUID | unix.MS_NOEXEC | unix.MS_NODEV)
	if err := unix.Mount("proc", target, "proc", flags, ""); err != nil {
		if errors.Is(err, syscall.EBUSY) {
			return nil
		}
		return fmt.Errorf("rootfs: mount proc: %w", err)
	}
	return nil
}

func makeMountPrivate(rootfs string) error {
	if err := unix.Mount(rootfs, rootfs, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return fmt.Errorf("rootfs: bind mount: %w", err)
	}
	if err := unix.Mount("", rootfs, "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		_ = unix.Unmount(rootfs, unix.MNT_DETACH)
		return fmt.Errorf("rootfs: make private: %w", err)
	}
	return nil
}

func ensureDeviceNodes(devDir string) error {
	if err := os.MkdirAll(devDir, 0o755); err != nil {
		return fmt.Errorf("rootfs: prepare dev dir: %w", err)
	}
	devices := []struct {
		name  string
		mode  uint32
		major uint32
		minor uint32
	}{
		{"null", unix.S_IFCHR | 0o666, 1, 3},
		{"zero", unix.S_IFCHR | 0o666, 1, 5},
		{"full", unix.S_IFCHR | 0o666, 1, 7},
		{"random", unix.S_IFCHR | 0o666, 1, 8},
		{"urandom", unix.S_IFCHR | 0o666, 1, 9},
		{"tty", unix.S_IFCHR | 0o666, 5, 0},
	}
	for _, dev := range devices {
		path := filepath.Join(devDir, dev.name)
		if info, err := os.Lstat(path); err == nil {
			if info.Mode()&os.ModeDevice != 0 {
				continue
			}
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("rootfs: remove non-device %s: %w", path, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := unix.Mknod(path, dev.mode, int(unix.Mkdev(dev.major, dev.minor))); err != nil {
			return fmt.Errorf("rootfs: create device %s: %w", path, err)
		}
	}
	return nil
}

func cleanupRootfs(rootfs string) {
	if rootfs == "" {
		return
	}
	target := filepath.Join(rootfs, "proc")
	if err := unix.Unmount(target, unix.MNT_DETACH); err != nil {
		if err != syscall.EINVAL && err != syscall.ENOENT {
			// best-effort; log if logger available
			fmt.Fprintf(os.Stderr, "minioci: unmount %s failed: %v\n", target, err)
		}
	}
	if err := unix.Unmount(rootfs, unix.MNT_DETACH); err != nil {
		if err != syscall.EINVAL && err != syscall.ENOENT {
			fmt.Fprintf(os.Stderr, "minioci: unmount rootfs %s failed: %v\n", rootfs, err)
		}
	}
}

func (r *RuntimeImpl) buildSpawnOptions(spec *oci.Config, st *state.State) ns.SpawnOptions {
	nsCfg := deriveNamespaceConfig(spec)
	if !nsCfg.Mount {
		nsCfg.Mount = true
	}
	opts := ns.SpawnOptions{
		RootfsPath: st.RootfsPath,
		Namespaces: nsCfg,
		Logger:     r.logger,
	}
	if spec.Linux != nil {
		opts.UIDMap = spec.Linux.UIDMappings
		opts.GIDMap = spec.Linux.GIDMappings
	}
	opts.UseUserNS = r.rootlessRequested(st) || namespaceRequested(spec, "user")
	return opts
}

func (r *RuntimeImpl) rootlessRequested(st *state.State) bool {
	if st.Data == nil {
		return false
	}
	raw, ok := st.Data[internalRootlessKey]
	if !ok {
		return false
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false
	}
	return v
}

func deriveNamespaceConfig(spec *oci.Config) ns.NamespaceConfig {
	var cfg ns.NamespaceConfig
	if spec == nil || spec.Linux == nil {
		cfg.Mount = true
		return cfg
	}
	for _, entry := range spec.Linux.Namespaces {
		switch entry.Type {
		case "mount":
			cfg.Mount = true
		case "pid":
			cfg.PID = true
		case "network":
			cfg.Net = true
		case "ipc":
			cfg.IPC = true
		case "uts":
			cfg.UTS = true
		case "cgroup":
			cfg.Cgroup = true
		}
	}
	return cfg
}

func namespaceRequested(spec *oci.Config, kind string) bool {
	if spec == nil || spec.Linux == nil {
		return false
	}
	for _, entry := range spec.Linux.Namespaces {
		if entry.Type == kind {
			return true
		}
	}
	return false
}

func cloneAnnotations(src map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (r *RuntimeImpl) systemdScopeRequested(st *state.State) bool {
	if st.Data == nil {
		return false
	}
	val := st.Data[internalSystemdScopeKey]
	ok, err := strconv.ParseBool(val)
	if err != nil {
		return false
	}
	return ok
}

func (r *RuntimeImpl) attachSystemdScope(ctx context.Context, st *state.State, pid int) {
	if !r.systemdScopeRequested(st) || pid <= 0 {
		return
	}
	userMode := false
	if st.Data != nil {
		if raw := st.Data[internalSystemdUserKey]; raw != "" {
			userMode, _ = strconv.ParseBool(raw)
		}
	}
	client, err := systemd.NewClient(userMode)
	if err != nil {
		if r.logger != nil {
			r.logger.Debugf("systemd: skip scope for %s: %v", st.ID, err)
		}
		return
	}
	unit := st.Data[internalSystemdUnitKey]
	if unit == "" {
		unit = fmt.Sprintf("minioci-%s.scope", st.ID)
	}
	props := map[string]interface{}{
		"Description": fmt.Sprintf("minioci container %s", st.ID),
	}
	if err := client.CreateScope(unit, []uint32{uint32(pid)}, props); err != nil {
		if r.logger != nil {
			r.logger.Debugf("systemd: scope attach failed for %s: %v", st.ID, err)
		}
	}
}
