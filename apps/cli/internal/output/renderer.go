package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"reflect"

	"github.com/olekukonko/tablewriter"
	"gopkg.in/yaml.v3"
)

type Tabular interface {
	Headers() []string
	Rows() [][]string
}

type ErrorPayload struct {
	Success bool        `json:"success" yaml:"success"`
	Error   ErrorDetail `json:"error" yaml:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
	Hint    string `json:"hint" yaml:"hint"`
}

type Renderer struct {
	stdout io.Writer
	stderr io.Writer
	format string
}

func NewRenderer(stdout, stderr io.Writer, format string) *Renderer {
	if format == "" {
		format = "table"
	}
	return &Renderer{
		stdout: stdout,
		stderr: stderr,
		format: format,
	}
}

func (r *Renderer) SetFormat(format string) {
	r.format = format
}

func (r *Renderer) Format() string { return r.format }

func (r *Renderer) Render(data interface{}, err error) {
	if err != nil {
		r.renderError(err)
		return
	}

	if data == nil {
		return
	}

	switch r.format {
	case "json":
		r.renderJSON(data)
	case "yaml":
		r.renderYAML(data)
	case "csv":
		r.renderCSV(data)
	case "raw":
		r.renderRaw(data)
	case "table", "pretty":
		r.renderTable(data)
	default:
		r.renderTable(data)
	}
}

func (r *Renderer) renderError(err error) {
	payload := ErrorPayload{
		Success: false,
		Error: ErrorDetail{
			Code:    "CLI_ERROR",
			Message: err.Error(),
			Hint:    "Check connection settings, credentials, or use 'breno doctor' for diagnostic tests.",
		},
	}

	// If error implements a custom structured error, we can extract details
	if customErr, ok := err.(interface {
		Code() string
		Hint() string
	}); ok {
		payload.Error.Code = customErr.Code()
		payload.Error.Hint = customErr.Hint()
	}

	switch r.format {
	case "json":
		enc := json.NewEncoder(r.stderr)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
	case "yaml":
		enc := yaml.NewEncoder(r.stderr)
		_ = enc.Encode(payload)
	default:
		fmt.Fprintf(r.stderr, "Error [%s]: %s\nHint: %s\n", payload.Error.Code, payload.Error.Message, payload.Error.Hint)
	}
}

func (r *Renderer) renderJSON(data interface{}) {
	enc := json.NewEncoder(r.stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(data)
}

func (r *Renderer) renderYAML(data interface{}) {
	enc := yaml.NewEncoder(r.stdout)
	_ = enc.Encode(data)
}

func (r *Renderer) renderRaw(data interface{}) {
	if str, ok := data.(string); ok {
		fmt.Fprintln(r.stdout, str)
		return
	}
	if bytes, ok := data.([]byte); ok {
		_, _ = r.stdout.Write(bytes)
		fmt.Fprintln(r.stdout)
		return
	}
	fmt.Fprintf(r.stdout, "%v\n", data)
}

func (r *Renderer) renderCSV(data interface{}) {
	writer := csv.NewWriter(r.stdout)
	defer writer.Flush()

	if tab, ok := data.(Tabular); ok {
		_ = writer.Write(tab.Headers())
		_ = writer.WriteAll(tab.Rows())
		return
	}

	// Dynamic reflection-based CSV fallback
	val := reflect.ValueOf(data)
	if val.Kind() == reflect.Slice {
		if val.Len() == 0 {
			return
		}
		first := val.Index(0)
		if first.Kind() == reflect.Map {
			// Extract keys as header
			var headers []string
			for _, k := range first.MapKeys() {
				headers = append(headers, fmt.Sprintf("%v", k.Interface()))
			}
			_ = writer.Write(headers)

			for i := 0; i < val.Len(); i++ {
				item := val.Index(i)
				var row []string
				for _, k := range item.MapKeys() {
					row = append(row, fmt.Sprintf("%v", item.MapIndex(k).Interface()))
				}
				_ = writer.Write(row)
			}
		}
	}
}

func (r *Renderer) renderTable(data interface{}) {
	if tab, ok := data.(Tabular); ok {
		table := tablewriter.NewWriter(r.stdout)
		table.SetHeader(tab.Headers())
		table.SetAutoWrapText(true)
		table.SetAutoFormatHeaders(true)
		table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
		table.SetAlignment(tablewriter.ALIGN_LEFT)
		table.SetCenterSeparator("")
		table.SetColumnSeparator("")
		table.SetRowSeparator("")
		table.SetHeaderLine(true)
		table.SetBorder(false)
		table.SetTablePadding("  ")
		table.SetNoWhiteSpace(true)
		table.AppendBulk(tab.Rows())
		table.Render()
		return
	}

	// String fallback
	if str, ok := data.(string); ok {
		fmt.Fprintln(r.stdout, str)
		return
	}

	// Generic reflection key-value table
	val := reflect.ValueOf(data)
	if val.Kind() == reflect.Map {
		table := tablewriter.NewWriter(r.stdout)
		table.SetHeader([]string{"Key", "Value"})
		table.SetBorder(false)
		for _, k := range val.MapKeys() {
			table.Append([]string{
				fmt.Sprintf("%v", k.Interface()),
				fmt.Sprintf("%v", val.MapIndex(k).Interface()),
			})
		}
		table.Render()
		return
	}

	// JSON fallback for unknown structs
	r.renderJSON(data)
}
