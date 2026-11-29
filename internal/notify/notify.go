// Package notify plays the app's sounds and shows toasts.
package notify

// Sound names.
const (
	Sent     = "sent"
	Practice = "practice"
	Held     = "held"
	Error    = "error"
)

// Notifier must not block its caller.
type Notifier interface {
	Sound(name string)
	Toast(text string)
}
