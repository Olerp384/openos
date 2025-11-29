# minioci (README2)

## 1. Краткое описание проекта и его цели
Минимальный runtime minioci реализует базовый набор OCI-команд, опираясь только на примитивы ядра Linux и язык Go. Цель — предоставить понятную, модульную и расширяемую платформу для экспериментов с контейнерами без зависимости от runc или Docker, но с совместимостью с OCI bundle.

## 2. Поддерживаемые возможности
- **Команды OCI**: `create`, `start`, `run`, `state`, `kill`, `delete` — позволяют развернуть и управлять жизненным циклом контейнера.
- **Rootless-режим**: выполняется через user namespaces, требует заранее описанных UID/GID-мэппингов и делегированного поддерева cgroup v2; ограничения — отсутствие прямого доступа к устройствам и необходимость современного ядра.
- **Ядро Linux**: используются `clone`/`unshare` для namespaces (PID, NET, IPC, UTS, CGROUP, USER, MOUNT), cgroup v2 для CPU/memory/pids, seccomp-фильтр allowlist, подготовка SELinux-меток (пока заглушка).
- **systemd**: по запросу создаётся transient scope (system или user mode), PID init-процесса прикрепляется к нему; при отсутствии systemd механизм безопасно отключается.

## 3. Архитектура
- **Схема runtime**: CLI вызывает `RuntimeImpl`, который загружает OCI-конфиг (`internal/oci`), подготавливает namespaces (`internal/ns`), cgroups (`internal/cgroups`), seccomp (`internal/seccomp`), SELinux (`internal/selinux`), systemd (`internal/systemd`), ведёт состояние (`internal/state`) и пишет логи (`internal/log`).
- **Структура каталогов**:
  - `cmd/minioci/` — CLI и точка входа.
  - `internal/runtime/` — основная логика Runtime.
  - `internal/oci/` — типы и парсер config.json.
  - `internal/ns/`, `internal/cgroups/`, `internal/seccomp/`, `internal/selinux/`, `internal/systemd/`, `internal/state/`, `internal/log/` — подсистемы для ядра и инфраструктуры.

## 4. Установка
- **Требования**: Go 1.22+, ядро Linux 5.8+ с включёнными user namespaces, cgroup v2, seccomp, SELinux (по необходимости), systemd 241+ для scope-интеграции.
- **Сборка**: запуск выполняется из локального дерева исходников.
  ```bash
  go build ./cmd/minioci
  ```

## 5. Быстрый старт
1. **Rootfs**: подготовить минимальный rootfs (например, распаковать busybox в `bundle/rootfs`).
2. **OCI bundle**: создать `bundle/config.json` с описанием `process`, `root`, `linux` (namespaces, uid/gid mappings, ресурсы).
3. **Команды**:
   ```bash
   minioci create --bundle ./bundle <id>
   minioci start <id>
   minioci run --bundle ./bundle <id>
   minioci state <id>
   minioci kill --signal TERM <id>
   minioci delete <id>
   ```
   Дополнительные флаги: `--root`, `--cgroup-root`, `--rootless`, `--systemd-scope`, `--systemd-user`, `--systemd-unit`.

## 6. Безопасность
- **Механизмы**: namespaces, chroot/pivot_root, cgroups v2, seccomp allowlist, SELinux (заглушка). Инициализация PID выполняется внутри выделенных пространств имён и cgroup.
- **Ограничения**: отсутствует управление устройствами, AppArmor, полноценный pivot_root; rootless зависит от делегированных cgroup. Рекомендуется использовать современные ядра, отдельного пользователя и минимальные seccomp-наборы.

## 7. План развития
- Поддержка дополнительных команд OCI (exec, pause, resume), хуков, checkpoint/restore.
- Завершение SELinux/AppArmor интеграции, расширение seccomp, добавление управления устройствами и mounts.
- Реализация полноценного DBus-клиента systemd, интеграции с CRI/CNI, поддержка shim-процессов и работа с pod-ориентированными сценариями.
