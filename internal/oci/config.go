package oci

import (
    "encoding/json"
    "fmt"
    "os"
    "strings"
)

// Config mirrors the subset of the OCI runtime specification consumed by minioci.
type Config struct {
    Version     string            `json:"ociVersion"`
    Process     *Process          `json:"process"`
    Root        *Root             `json:"root"`
    Linux       *Linux            `json:"linux"`
    Annotations map[string]string `json:"annotations"`
}

// Process describes the initial process executed inside the container.
type Process struct {
    Args            []string            `json:"args"`
    Env             []string            `json:"env"`
    Cwd             string              `json:"cwd"`
    User            User                `json:"user"`
    Capabilities    *ProcessCapabilities `json:"capabilities"`
    SelinuxLabel    string              `json:"selinuxLabel"`
    NoNewPrivileges bool                `json:"noNewPrivileges"`
}

// User contains UID/GID information for the container process.
type User struct {
    UID            uint32   `json:"uid"`
    GID            uint32   `json:"gid"`
    AdditionalGids []uint32 `json:"additionalGids"`
    Username       string   `json:"username"`
}

// ProcessCapabilities mirrors Linux capabilities configuration.
type ProcessCapabilities struct {
    Bounding    []string `json:"bounding"`
    Effective   []string `json:"effective"`
    Inheritable []string `json:"inheritable"`
    Permitted   []string `json:"permitted"`
    Ambient     []string `json:"ambient"`
}

// Root defines the root filesystem for the container.
type Root struct {
    Path     string `json:"path"`
    Readonly bool   `json:"readonly"`
}

// Linux captures Linux-specific settings from the OCI spec.
type Linux struct {
    Namespaces   []LinuxNamespace `json:"namespaces"`
    UIDMappings  []LinuxIDMapping `json:"uidMappings"`
    GIDMappings  []LinuxIDMapping `json:"gidMappings"`
    Resources    *LinuxResources  `json:"resources"`
    Seccomp      *LinuxSeccomp    `json:"seccomp"`
    MountLabel   string           `json:"mountLabel"`
}

// LinuxNamespace declares one namespace to join or create.
type LinuxNamespace struct {
    Type string `json:"type"`
    Path string `json:"path"`
}

// LinuxIDMapping configures user namespace ID mappings.
type LinuxIDMapping struct {
    ContainerID uint32 `json:"containerID"`
    HostID      uint32 `json:"hostID"`
    Size        uint32 `json:"size"`
}

// LinuxResources models cgroup v2 resource limits.
type LinuxResources struct {
    CPU    *LinuxCPU    `json:"cpu"`
    Memory *LinuxMemory `json:"memory"`
    Pids   *LinuxPids   `json:"pids"`
}

// LinuxCPU represents CPU related limits.
type LinuxCPU struct {
    Shares uint64 `json:"shares"`
    Quota  int64  `json:"quota"`
    Period uint64 `json:"period"`
    Cpus   string `json:"cpus"`
    Mems   string `json:"mems"`
}

// LinuxMemory represents memory related limits.
type LinuxMemory struct {
    Limit       *int64 `json:"limit"`
    Reservation *int64 `json:"reservation"`
    Swap        *int64 `json:"swap"`
}

// LinuxPids limits the number of processes allowed.
type LinuxPids struct {
    Limit int64 `json:"limit"`
}

// LinuxSeccomp stores seccomp filter configuration.
type LinuxSeccomp struct {
    DefaultAction string         `json:"defaultAction"`
    Architectures []string       `json:"architectures"`
    Syscalls      []LinuxSyscall `json:"syscalls"`
}

// LinuxSyscall describes seccomp syscall match configuration.
type LinuxSyscall struct {
    Names  []string          `json:"names"`
    Action string            `json:"action"`
    Args   []LinuxSeccompArg `json:"args"`
}

// LinuxSeccompArg is a single seccomp argument rule.
type LinuxSeccompArg struct {
    Index    uint   `json:"index"`
    Value    uint64 `json:"value"`
    ValueTwo uint64 `json:"valueTwo"`
    Op       string `json:"op"`
}

// LoadConfig reads an OCI config.json from the provided path and performs
// minimal validation required by the runtime.
//
// Example usage within internal/runtime:
//  cfgPath := filepath.Join(opts.Bundle, "config.json")
//  cfg, err := oci.LoadConfig(cfgPath)
//  if err != nil {
//      return err
//  }
//  _ = cfg.Process.Args // runtime then uses cfg to configure namespaces, etc.
func LoadConfig(path string) (*Config, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("read config: %w", err)
    }
    var cfg Config
    if err := json.Unmarshal(data, &cfg); err != nil {
        return nil, fmt.Errorf("unmarshal config: %w", err)
    }
    if err := cfg.validate(); err != nil {
        return nil, err
    }
    return &cfg, nil
}

func (c *Config) validate() error {
    if c.Process == nil {
        return fmt.Errorf("oci: process section is required")
    }
    if len(c.Process.Args) == 0 {
        return fmt.Errorf("oci: process.args must include at least one entry")
    }
    if c.Root == nil {
        return fmt.Errorf("oci: root section is required")
    }
    if strings.TrimSpace(c.Root.Path) == "" {
        return fmt.Errorf("oci: root.path must not be empty")
    }
    if c.Process.Cwd == "" {
        c.Process.Cwd = "/"
    }
    return nil
}
