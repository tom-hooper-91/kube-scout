package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Styles
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("12")).
			PaddingBottom(1)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("240")).
			PaddingRight(1)

	greenStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	yellowStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	redStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(0, 1)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			PaddingTop(1)
)

// PodInfo holds displayable pod data.
type PodInfo struct {
	Namespace  string
	Name       string
	Ready      string
	Status     string
	Restarts   int32
	Age        time.Duration
	CPUReq     resource.Quantity
	MemReq     resource.Quantity
}

// EventInfo holds displayable event data.
type EventInfo struct {
	Time    time.Time
	Type    string
	Reason  string
	Object  string
	Message string
}

// HealthSummary holds cluster health counts.
type HealthSummary struct {
	Healthy  int
	Warning  int
	Critical int
}

// Model is the bubbletea model for the dashboard.
type Model struct {
	clientset  *kubernetes.Clientset
	namespace  string
	pods       []PodInfo
	events     []EventInfo
	health     HealthSummary
	width      int
	height     int
	err        error
	lastUpdate time.Time
	tab        int // 0=pods, 1=events
}

type tickMsg time.Time
type dataMsg struct {
	pods   []PodInfo
	events []EventInfo
	health HealthSummary
}
type errMsg error

// NewModel creates a new dashboard model.
func NewModel(clientset *kubernetes.Clientset, namespace string) Model {
	return Model{
		clientset: clientset,
		namespace: namespace,
		tab:       0,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(fetchData(m.clientset, m.namespace), tickEvery())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab", "right", "l":
			m.tab = (m.tab + 1) % 2
		case "shift+tab", "left", "h":
			m.tab = (m.tab + 2 - 1) % 2
		case "r":
			return m, fetchData(m.clientset, m.namespace)
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case dataMsg:
		m.pods = msg.pods
		m.events = msg.events
		m.health = msg.health
		m.lastUpdate = time.Now()
		m.err = nil
	case errMsg:
		m.err = msg
		m.lastUpdate = time.Now()
	case tickMsg:
		return m, tea.Batch(fetchData(m.clientset, m.namespace), tickEvery())
	}
	return m, nil
}

func (m Model) View() string {
	if m.width == 0 {
		return "Loading... (waiting for terminal size)"
	}

	var b strings.Builder

	// Title
	title := titleStyle.Render("⎈ kube-scout dashboard")
	if m.namespace != "" {
		title += dimStyle.Render(fmt.Sprintf("  namespace: %s", m.namespace))
	}
	b.WriteString(title + "\n")

	// Error banner (if any)
	if m.err != nil {
		errBanner := redStyle.Render(fmt.Sprintf("  ✗ Error: %v", m.err))
		b.WriteString(errBanner + "\n")
		b.WriteString(dimStyle.Render("  Check your kubeconfig and cluster connectivity. Press 'r' to retry.") + "\n")
	}

	// Health bar
	b.WriteString(m.renderHealthBar() + "\n")

	// Tab bar
	b.WriteString(m.renderTabs() + "\n\n")

	// Content
	contentHeight := m.height - 10
	if contentHeight < 5 {
		contentHeight = 5
	}

	switch m.tab {
	case 0:
		b.WriteString(m.renderPods(contentHeight))
	case 1:
		b.WriteString(m.renderEvents(contentHeight))
	}

	// Footer
	b.WriteString("\n")
	b.WriteString(helpStyle.Render("tab/←→: switch panels • r: refresh • q: quit"))
	if !m.lastUpdate.IsZero() {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  (updated %s ago)", time.Since(m.lastUpdate).Round(time.Second))))
	}

	return b.String()
}

func (m Model) renderHealthBar() string {
	h := m.health
	total := h.Healthy + h.Warning + h.Critical
	if total == 0 {
		return dimStyle.Render("No resources found")
	}

	return fmt.Sprintf("  %s %s %s",
		greenStyle.Render(fmt.Sprintf("✓ %d healthy", h.Healthy)),
		yellowStyle.Render(fmt.Sprintf("⚠ %d warning", h.Warning)),
		redStyle.Render(fmt.Sprintf("✗ %d critical", h.Critical)),
	)
}

func (m Model) renderTabs() string {
	tabs := []string{"Pods", "Events"}
	var rendered []string
	for i, t := range tabs {
		if i == m.tab {
			rendered = append(rendered, headerStyle.Render(" "+t+" "))
		} else {
			rendered = append(rendered, dimStyle.Render(" "+t+" "))
		}
	}
	return strings.Join(rendered, "  ")
}

func (m Model) renderPods(maxLines int) string {
	if len(m.pods) == 0 {
		if m.err != nil {
			return redStyle.Render("  No pods found — see error above")
		}
		if m.lastUpdate.IsZero() {
			return dimStyle.Render("  Fetching pods...")
		}
		return dimStyle.Render("  No pods found")
	}

	var b strings.Builder
	header := fmt.Sprintf("  %-20s %-30s %-8s %-20s %-10s %-8s %-8s %-8s",
		"NAMESPACE", "NAME", "READY", "STATUS", "RESTARTS", "AGE", "CPU", "MEM")
	b.WriteString(dimStyle.Render(header) + "\n")

	shown := 0
	for _, pod := range m.pods {
		if shown >= maxLines-1 {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  ... and %d more", len(m.pods)-shown)))
			break
		}

		statusStr := colorizeStatus(pod.Status)
		name := pod.Name
		if len(name) > 28 {
			name = name[:25] + "..."
		}

		cpuStr := formatQuantity(pod.CPUReq)
		memStr := formatQuantity(pod.MemReq)

		b.WriteString(fmt.Sprintf("  %-20s %-30s %-8s %-20s %-10d %-8s %-8s %-8s\n",
			pod.Namespace, name, pod.Ready, statusStr, pod.Restarts, formatAge(pod.Age), cpuStr, memStr))
		shown++
	}

	return b.String()
}

func (m Model) renderEvents(maxLines int) string {
	if len(m.events) == 0 {
		return dimStyle.Render("  No events found")
	}

	var b strings.Builder
	header := fmt.Sprintf("  %-8s %-10s %-15s %-25s %s",
		"AGE", "TYPE", "REASON", "OBJECT", "MESSAGE")
	b.WriteString(dimStyle.Render(header) + "\n")

	shown := 0
	for _, event := range m.events {
		if shown >= maxLines-1 {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  ... and %d more", len(m.events)-shown)))
			break
		}

		typeStr := event.Type
		if event.Type == "Warning" {
			typeStr = yellowStyle.Render("Warning")
		} else {
			typeStr = greenStyle.Render("Normal")
		}

		message := event.Message
		if len(message) > 50 {
			message = message[:47] + "..."
		}

		age := time.Since(event.Time).Round(time.Second)
		b.WriteString(fmt.Sprintf("  %-8s %-10s %-15s %-25s %s\n",
			formatAge(age), typeStr, event.Reason, event.Object, message))
		shown++
	}

	return b.String()
}

func colorizeStatus(status string) string {
	switch status {
	case "Running", "Completed", "Succeeded":
		return greenStyle.Render(status)
	case "Pending", "ContainerCreating", "PodInitializing", "Terminating":
		return yellowStyle.Render(status)
	case "CrashLoopBackOff", "Error", "Failed", "ImagePullBackOff", "OOMKilled":
		return redStyle.Render(status)
	default:
		return status
	}
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func formatQuantity(q resource.Quantity) string {
	if q.IsZero() {
		return "-"
	}
	return q.String()
}

// fetchData queries the K8s API and returns a dataMsg.
func fetchData(clientset *kubernetes.Clientset, namespace string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		// Fetch pods
		podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return errMsg(err)
		}

		var pods []PodInfo
		health := HealthSummary{}

		for _, pod := range podList.Items {
			ready := 0
			total := len(pod.Spec.Containers)
			var restarts int32

			for _, cs := range pod.Status.ContainerStatuses {
				if cs.Ready {
					ready++
				}
				restarts += cs.RestartCount
			}

			status := string(pod.Status.Phase)
			for _, cs := range pod.Status.ContainerStatuses {
				if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
					status = cs.State.Waiting.Reason
					break
				}
				if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
					status = cs.State.Terminated.Reason
					break
				}
			}

			switch status {
			case "CrashLoopBackOff", "Error", "Failed", "ImagePullBackOff", "OOMKilled":
				health.Critical++
			case "Pending":
				health.Warning++
			default:
				health.Healthy++
			}

			pods = append(pods, PodInfo{
				Namespace: pod.Namespace,
				Name:      pod.Name,
				Ready:     fmt.Sprintf("%d/%d", ready, total),
				Status:    status,
				Restarts:  restarts,
				Age:       time.Since(pod.CreationTimestamp.Time),
				CPUReq:    totalResourceRequest(pod, "cpu"),
				MemReq:    totalResourceRequest(pod, "memory"),
			})
		}

		// Sort: unhealthy first
		sort.Slice(pods, func(i, j int) bool {
			iPriority := statusPriority(pods[i].Status)
			jPriority := statusPriority(pods[j].Status)
			if iPriority != jPriority {
				return iPriority < jPriority
			}
			return pods[i].Name < pods[j].Name
		})

		// Fetch events
		eventList, err := clientset.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return errMsg(err)
		}

		var events []EventInfo
		for _, event := range eventList.Items {
			eventTime := event.LastTimestamp.Time
			if eventTime.IsZero() {
				eventTime = event.CreationTimestamp.Time
			}

			events = append(events, EventInfo{
				Time:    eventTime,
				Type:    event.Type,
				Reason:  event.Reason,
				Object:  fmt.Sprintf("%s/%s", event.InvolvedObject.Kind, event.InvolvedObject.Name),
				Message: event.Message,
			})
		}

		// Sort events: newest first
		sort.Slice(events, func(i, j int) bool {
			return events[i].Time.After(events[j].Time)
		})

		return dataMsg{pods: pods, events: events, health: health}
	}
}

func statusPriority(status string) int {
	switch status {
	case "CrashLoopBackOff", "Error", "Failed", "ImagePullBackOff", "OOMKilled":
		return 0
	case "Pending":
		return 1
	default:
		return 2
	}
}

func totalResourceRequest(pod corev1.Pod, resourceName string) resource.Quantity {
	total := resource.Quantity{}
	for _, container := range pod.Spec.Containers {
		if req, ok := container.Resources.Requests[corev1.ResourceName(resourceName)]; ok {
			total.Add(req)
		}
	}
	return total
}

func tickEvery() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}
