// Package notice shows a short message when there is no window yet.
package notice

// Error tells the player why a program ended. It returns when the message
// was closed, or at once where the system has no way to show one.
func Error(message string) { show(message) }
