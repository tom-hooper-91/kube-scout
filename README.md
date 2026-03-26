# kube-scout

A Kubernetes cluster explorer and health monitor CLI, built in Go.

## Quick Start

```bash
# Build
go build -o kube-scout ./cmd/kube-scout

# Or run directly
go run ./cmd/kube-scout <command>
```

## Commands

| Command | Description |
|---------|-------------|
| `cluster` | Show cluster version, nodes, and status |
| `pods` | List pods with status, restarts, age |
| `services` | List services with type, ports |
| `deployments` | List deployments with replica counts |
| `health` | Scan cluster for common issues |
| `diagnose <pod>` | Deep-dive into a pod's state, events, and logs |
| `events` | Show recent cluster events |
| `logs <pod>` | View/stream pod logs |
| `dashboard` | Full-screen live TUI dashboard |

## Common Flags

- `--kubeconfig` — Path to kubeconfig file (defaults to `~/.kube/config`)
- `-n, --namespace` — Filter to a specific namespace (default: all)
- `--warning-only` — (events) Show only warning events
- `-f, --follow` — (logs) Stream logs in real-time
- `--tail` — (logs) Number of lines from the end (default: 50)
- `-c, --container` — (logs) Specific container in multi-container pods
- `-p, --previous` — (logs) Logs from previous container instance

## Examples

```bash
# Check cluster health
kube-scout health

# Diagnose a crashlooping pod
kube-scout diagnose my-pod -n my-namespace

# Watch logs in real-time
kube-scout logs my-pod -n my-namespace -f

# Launch the live dashboard
kube-scout dashboard -n my-namespace
```

## Local Development

```bash
# Create a local kind cluster with sample workloads
kind create cluster --name scout-lab
kubectl apply -f deploy/sample-workloads.yaml

# Run against the cluster
go run ./cmd/kube-scout health -n scout-demo
```

## Tech Stack

- [client-go](https://github.com/kubernetes/client-go) — Kubernetes API client
- [cobra](https://github.com/spf13/cobra) — CLI framework
- [bubbletea](https://github.com/charmbracelet/bubbletea) — TUI framework
- [lipgloss](https://github.com/charmbracelet/lipgloss) — TUI styling
- [fatih/color](https://github.com/fatih/color) — Terminal colours
