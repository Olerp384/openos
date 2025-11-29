package seccomp

import (
	"fmt"
	"sort"
	"unsafe"

	"golang.org/x/sys/unix"

	"minioci/internal/oci"
)

// Profile captures a prepared seccomp allowlist ready to be installed.
type Profile struct {
	allowedSyscalls []uint32
}

// LoadProfile converts an OCI seccomp section into the runtime Profile representation. When cfg is
// nil a conservative default allowlist is used to keep early development comfortable.
func LoadProfile(cfg *oci.LinuxSeccomp) (*Profile, error) {
	allow := make(map[uint32]struct{})
	for _, name := range defaultAllowlist {
		if nr, ok := syscallNumber(name); ok {
			allow[nr] = struct{}{}
		}
	}
	if cfg != nil {
		if cfg.DefaultAction != "SCMP_ACT_KILL" && cfg.DefaultAction != "SCMP_ACT_KILL_PROCESS" {
			return nil, fmt.Errorf("seccomp: only kill default action supported")
		}
		for _, sc := range cfg.Syscalls {
			if sc.Action != "SCMP_ACT_ALLOW" {
				return nil, fmt.Errorf("seccomp: only allow actions supported")
			}
			for _, name := range sc.Names {
				nr, ok := syscallNumber(name)
				if !ok {
					return nil, fmt.Errorf("seccomp: unknown syscall %q", name)
				}
				allow[nr] = struct{}{}
			}
		}
	}
	if len(allow) == 0 {
		return nil, fmt.Errorf("seccomp: allowlist empty")
	}
	var allowed []uint32
	for nr := range allow {
		allowed = append(allowed, nr)
	}
	sort.Slice(allowed, func(i, j int) bool { return allowed[i] < allowed[j] })
	return &Profile{allowedSyscalls: allowed}, nil
}

// ApplyProfile installs the seccomp profile for the calling thread. This must happen in the child
// process after clone but before exec of the container payload.
func ApplyProfile(p *Profile) error {
	if p == nil {
		return nil
	}
	prog, err := buildFilter(p.allowedSyscalls)
	if err != nil {
		return err
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, uintptr(1), 0, 0, 0); err != nil {
		return fmt.Errorf("seccomp: no_new_privs: %w", err)
	}
	if err := unix.Prctl(unix.PR_SET_SECCOMP, uintptr(unix.SECCOMP_MODE_FILTER), uintptr(unsafe.Pointer(prog)), 0, 0); err != nil {
		return fmt.Errorf("seccomp: apply filter: %w", err)
	}
	return nil
}

func buildFilter(allowed []uint32) (*unix.SockFprog, error) {
	if len(allowed) == 0 {
		return nil, fmt.Errorf("seccomp: allowlist empty")
	}
	const (
		seccompDataOffsetNR   = 0
		seccompDataOffsetArch = 4
	)
	ins := []unix.SockFilter{
		// Validate architecture (AUDIT_ARCH_X86_64).
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: seccompDataOffsetArch},
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: unix.AUDIT_ARCH_X86_64, Jt: 1, Jf: 0},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_KILL_PROCESS},
		// Load syscall number into accumulator.
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: seccompDataOffsetNR},
	}
	for _, nr := range allowed {
		ins = append(ins,
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: nr, Jt: 0, Jf: 1},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
		)
	}
	ins = append(ins, unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_KILL_PROCESS})
	prog := &unix.SockFprog{Len: uint16(len(ins)), Filter: &ins[0]}
	return prog, nil
}

func syscallNumber(name string) (uint32, bool) {
	nr, ok := amd64Syscalls[name]
	return uint32(nr), ok
}

var defaultAllowlist = []string{
	"read",
	"write",
	"close",
	"exit",
	"exit_group",
	"rt_sigreturn",
	"sigaltstack",
	"sigaction",
	"ioctl",
	"fstat",
	"lseek",
	"brk",
	"mmap",
	"munmap",
	"mprotect",
	"set_tid_address",
	"set_robust_list",
	"futex",
	"clock_gettime",
	"nanosleep",
	"getpid",
	"getppid",
	"pipe2",
	"dup",
	"dup2",
	"dup3",
}

var amd64Syscalls = map[string]int{
	"read":            unix.SYS_READ,
	"write":           unix.SYS_WRITE,
	"close":           unix.SYS_CLOSE,
	"exit":            unix.SYS_EXIT,
	"exit_group":      unix.SYS_EXIT_GROUP,
	"rt_sigreturn":    unix.SYS_RT_SIGRETURN,
	"sigaltstack":     unix.SYS_SIGALTSTACK,
	"sigaction":       unix.SYS_RT_SIGACTION,
	"ioctl":           unix.SYS_IOCTL,
	"fstat":           unix.SYS_FSTAT,
	"lseek":           unix.SYS_LSEEK,
	"brk":             unix.SYS_BRK,
	"mmap":            unix.SYS_MMAP,
	"munmap":          unix.SYS_MUNMAP,
	"mprotect":        unix.SYS_MPROTECT,
	"set_tid_address": unix.SYS_SET_TID_ADDRESS,
	"set_robust_list": unix.SYS_SET_ROBUST_LIST,
	"futex":           unix.SYS_FUTEX,
	"clock_gettime":   unix.SYS_CLOCK_GETTIME,
	"nanosleep":       unix.SYS_NANOSLEEP,
	"getpid":          unix.SYS_GETPID,
	"getppid":         unix.SYS_GETPPID,
	"pipe2":           unix.SYS_PIPE2,
	"dup":             unix.SYS_DUP,
	"dup2":            unix.SYS_DUP2,
	"dup3":            unix.SYS_DUP3,
}

// Validate ensures basic sanity for OCI seccomp definitions.
func Validate(cfg *oci.LinuxSeccomp) error {
	if cfg == nil {
		return nil
	}
	if cfg.DefaultAction == "" {
		return fmt.Errorf("seccomp: defaultAction is required")
	}
	for i, sc := range cfg.Syscalls {
		if len(sc.Names) == 0 {
			return fmt.Errorf("seccomp: syscall entry %d missing names", i)
		}
		if sc.Action == "" {
			return fmt.Errorf("seccomp: syscall entry %d missing action", i)
		}
	}
	return nil
}
