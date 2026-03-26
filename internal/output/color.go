package output

import (
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/fatih/color"
)

var (
	Green  = color.New(color.FgGreen)
	Yellow = color.New(color.FgYellow)
	Red    = color.New(color.FgRed)
	Bold   = color.New(color.Bold)
	Cyan   = color.New(color.FgCyan)
)

// StatusColor returns the appropriate color function for a pod/resource status.
func StatusColor(status string) *color.Color {
	switch status {
	case "Running", "Ready", "Active", "Completed", "Succeeded":
		return Green
	case "Pending", "ContainerCreating", "PodInitializing", "Terminating":
		return Yellow
	case "CrashLoopBackOff", "Error", "Failed", "ImagePullBackOff",
		"ErrImagePull", "OOMKilled", "NotReady":
		return Red
	default:
		return color.New(color.Reset)
	}
}

// ColoredStatus returns the status string colored appropriately.
func ColoredStatus(status string) string {
	return StatusColor(status).Sprint(status)
}

// Section prints a bold section header.
func Section(format string, args ...interface{}) {
	Bold.Printf("\n"+format+"\n", args...)
}

// NewTabWriter creates a tabwriter writing to stdout.
func NewTabWriter() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
}

// Warn prints a yellow warning line.
func Warn(w io.Writer, format string, args ...interface{}) {
	Yellow.Fprintf(w, "  ⚠ "+format+"\n", args...)
}

// Error prints a red error line.
func Error(w io.Writer, format string, args ...interface{}) {
	Red.Fprintf(w, "  ✗ "+format+"\n", args...)
}

// OK prints a green success line.
func OK(w io.Writer, format string, args ...interface{}) {
	Green.Fprintf(w, "  ✓ "+format+"\n", args...)
}

// Info prints a cyan info line.
func Info(w io.Writer, format string, args ...interface{}) {
	Cyan.Fprintf(w, "  ℹ "+format+"\n", args...)
}

// Summary prints a final summary with counts.
func Summary(total, healthy, warning, critical int) {
	fmt.Println()
	Bold.Printf("Summary: ")
	fmt.Printf("%d resources — ", total)
	Green.Printf("%d healthy", healthy)
	fmt.Print(", ")
	Yellow.Printf("%d warning", warning)
	fmt.Print(", ")
	Red.Printf("%d critical", critical)
	fmt.Println()
}
