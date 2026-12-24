package models

import "fmt"

// ConfigValidationError indicates a configuration validation error.
type ConfigValidationError struct {
	Field   string
	Value   interface{}
	Message string
}

func (e *ConfigValidationError) Error() string {
	if e.Value != nil {
		return fmt.Sprintf("config validation error for '%s' (value: %v): %s", e.Field, e.Value, e.Message)
	}
	return fmt.Sprintf("config validation error for '%s': %s", e.Field, e.Message)
}

// NewConfigValidationError creates a new ConfigValidationError.
func NewConfigValidationError(field string, value interface{}, message string) *ConfigValidationError {
	return &ConfigValidationError{
		Field:   field,
		Value:   value,
		Message: message,
	}
}

// MermaidRenderError indicates an error rendering a Mermaid diagram.
type MermaidRenderError struct {
	Path      string
	DiagramID string
	// DiagramIndex is the 1-based position of the failing diagram in the post.
	DiagramIndex int
	Mode         string
	Message      string
	Err          error
	Suggestion   string
}

func (e *MermaidRenderError) Error() string {
	msg := fmt.Sprintf("mermaid render error in %s (%s mode): %s", e.Path, e.Mode, e.Message)
	if e.Suggestion != "" {
		msg += fmt.Sprintf("\n\nSuggestion:\n%s", e.Suggestion)
	}
	return msg
}

func (e *MermaidRenderError) Unwrap() error {
	return e.Err
}

// NewMermaidRenderError creates a new MermaidRenderError.
func NewMermaidRenderError(path, mode, message string, err error) *MermaidRenderError {
	return &MermaidRenderError{
		Path:    path,
		Mode:    mode,
		Message: message,
		Err:     err,
	}
}
