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

### Cluster Exploration

| Command | Description |
|---------|-------------|
| `cluster` | Show cluster version, nodes, and status |
| `pods` | List pods with status, restarts, age, resource requests |
| `services` | List services with type, cluster IP, ports |
| `deployments` | List deployments with ready/desired replica counts |

### Health & Diagnostics

| Command | Description |
|---------|-------------|
| `health` | Scan cluster for crashlooping pods, pending pods, failed jobs, unready nodes |
| `diagnose <pod>` | Deep-dive into a pod — state, events, resources, logs |
| `events` | Show recent cluster events (with `--warning-only` filter) |
| `logs <pod>` | View or stream pod logs (`-f` to follow, `-p` for previous) |

### Live Dashboard

| Command | Description |
|---------|-------------|
| `dashboard` | Full-screen TUI dashboard with pods, events, and health summary |
| `dashboard --no-tui` | Simpler auto-refreshing text mode (if TUI doesn't render correctly) |

### Metrics & Resources

| Command | Description |
|---------|-------------|
| `top nodes` | Show CPU/memory usage per node (requires metrics-server) |
| `top pods` | Show CPU/memory usage per pod |
| `resources` | Compare resource requests vs actual usage, flag over/under-provisioned pods |

### Custom Operator

| Command | Description |
|---------|-------------|
| `healthchecks` | List HealthCheck custom resources and their status |
| `controller` | Run the HealthCheck controller (watches CRs, updates status) |

## Common Flags

- `--kubeconfig` — Path to kubeconfig file (defaults to `~/.kube/config`)
- `-n, --namespace` — Filter to a specific namespace (default: all)
- `--warning-only` — (events) Show only warning events
- `-f, --follow` — (logs) Stream logs in real-time
- `--tail` — (logs) Number of lines from the end (default: 50)
- `-c, --container` — (logs) Specific container in multi-container pods
- `-p, --previous` — (logs) Logs from previous container instance
- `--no-tui` — (dashboard) Use text mode instead of full TUI
- `--interval` — (dashboard, text mode) Refresh interval in seconds (default: 5)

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

# See actual CPU/memory usage
kube-scout top pods -n my-namespace

# Find over-provisioned workloads
kube-scout resources -n my-namespace

# List HealthCheck custom resources
kube-scout healthchecks
```

## Local Development

```bash
# Create a local kind cluster with sample workloads
kind create cluster --name scout-lab
kubectl apply -f deploy/sample-workloads.yaml

# Install metrics-server (needed for top/resources commands)
kubectl apply -f https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml
kubectl patch deployment metrics-server -n kube-system --type='json' \
  -p='[{"op": "add", "path": "/spec/template/spec/containers/0/args/-", "value": "--kubelet-insecure-tls"}]'

# Install the HealthCheck CRD and sample resources
kubectl apply -f deploy/healthcheck-crd.yaml
kubectl apply -f deploy/sample-healthchecks.yaml

# Run against the cluster
go run ./cmd/kube-scout health -n scout-demo

# Run the HealthCheck controller
go run ./cmd/kube-scout controller
```

### Stopping the Cluster

```bash
# Delete the cluster (removes all containers and kubeconfig context)
kind delete cluster --name scout-lab
```

## Tech Stack

- [client-go](https://github.com/kubernetes/client-go) — Kubernetes API client
- [cobra](https://github.com/spf13/cobra) — CLI framework
- [bubbletea](https://github.com/charmbracelet/bubbletea) — TUI framework
- [lipgloss](https://github.com/charmbracelet/lipgloss) — TUI styling
- [fatih/color](https://github.com/fatih/color) — Terminal colours
- [kind](https://kind.sigs.k8s.io/) — Local Kubernetes cluster (Kubernetes IN Docker)

## How It All Works

A high-level overview of the Kubernetes concepts this project uses, and how the pieces fit together.

### The Kubernetes API

Everything in Kubernetes is a **resource** exposed through a REST API. When you run `kubectl get pods`, kubectl is making an HTTP GET request to the API server at something like `GET /api/v1/namespaces/default/pods`. kube-scout does exactly the same thing, but using Go's **client-go** library instead of kubectl.

The **API server** is the brain of the cluster. Every component — kubectl, kube-scout, the scheduler, controllers — talks to the cluster through this single API.

### client-go: How We Talk to the Cluster

The `internal/kube/client.go` file creates a **clientset** — a collection of typed HTTP clients, one per API group. For example:

- `clientset.CoreV1().Pods("my-ns").List(...)` → `GET /api/v1/namespaces/my-ns/pods`
- `clientset.AppsV1().Deployments("").List(...)` → `GET /apis/apps/v1/deployments` (all namespaces)
- `clientset.CoreV1().Events("my-ns").List(...)` → `GET /api/v1/namespaces/my-ns/events`

**Authentication** is handled by the **kubeconfig** file (`~/.kube/config`). This file contains cluster addresses, certificates, and user credentials. When kind creates a cluster, it automatically adds a context to your kubeconfig.

### Pods, Deployments, and ReplicaSets

- A **Pod** is the smallest deployable unit — one or more containers running together on a node.
- A **Deployment** declares "I want 3 replicas of this pod template." It creates a **ReplicaSet** which ensures the right number of pods exist.
- When a pod crashes, the ReplicaSet notices (via the control loop) and creates a new one. This is why `diagnose` shows restart counts — K8s keeps restarting failed containers with exponential backoff (CrashLoopBackOff).

### Health Checking: What kube-scout Looks At

The `health` command checks several things:
- **Pod phase** (Pending, Running, Succeeded, Failed) and **container state** (Waiting, Running, Terminated) — these come from the pod's `.status` field.
- **Deployment ready replicas** vs desired — if `readyReplicas < replicas`, something is wrong.
- **Node conditions** — each node reports a `Ready` condition. If it's `False`, the node is unhealthy.
- **Events** — Kubernetes emits events for almost everything (scheduling, pulling images, crashes). Warning events are often the first clue something is wrong.

### Metrics Server: Actual Resource Usage

The `top` and `resources` commands use the **Metrics API** (`metrics.k8s.io`), which is served by the metrics-server deployment. Metrics-server scrapes **kubelet** on each node (kubelet gets data from **cAdvisor**, which monitors containers).

This is separate from resource **requests/limits** in the pod spec — those are what you *asked for*, metrics are what you're *actually using*. The `resources` command compares both to find mismatches.

### The Dashboard: Watch API and Bubbletea

The TUI dashboard uses Kubernetes' **watch** mechanism under the hood. Instead of polling, you can ask the API server to stream changes: `GET /api/v1/pods?watch=true` returns a stream of ADDED/MODIFIED/DELETED events. In kube-scout, we use polling (list every 5 seconds) for simplicity, but client-go's **informers** use watch + a local cache for efficiency — a pattern worth exploring next.

**Bubbletea** is an Elm-architecture TUI framework: you have a **Model** (state), an **Update** function (handles messages, returns new state), and a **View** function (renders state to a string). Messages like `dataMsg` and `tickMsg` drive the loop.

### Custom Resources and the Operator Pattern

This is the "boss level." Kubernetes lets you extend its API with **Custom Resource Definitions (CRDs)**. Our `HealthCheck` CRD (`deploy/healthcheck-crd.yaml`) tells the API server: "accept resources of kind HealthCheck with these fields."

Once the CRD is installed, you can `kubectl get healthchecks` just like built-in resources. But CRDs are just data — they don't *do* anything on their own.

The **controller** (`internal/controller/healthcheck.go`) is the code that makes them useful. It runs a **reconciliation loop**:

1. List all HealthCheck resources
2. For each one, check if it's time to run (based on `intervalSeconds`)
3. Look up the target deployment and check its ready replicas
4. Update the HealthCheck's `.status` subresource with the result
5. Repeat

This is the **operator pattern**: CRD + Controller = Operator. Real-world operators manage databases, certificates, and entire platforms using this same loop. Tools like **kubebuilder** and **operator-sdk** generate the boilerplate, but our hand-rolled version shows the core idea: **declare desired state → reconcile actual state → update status**.

### Project Structure

```
kube-scout/
├── cmd/kube-scout/         # Main entrypoint
├── internal/
│   ├── cmd/                # Cobra command definitions (one file per command)
│   ├── kube/               # Kubernetes client helpers (clientset, metrics)
│   ├── output/             # Colour and formatting helpers
│   ├── tui/                # Bubbletea dashboard model
│   └── controller/         # HealthCheck operator logic
└── deploy/                 # YAML manifests (sample workloads, CRD)
```
