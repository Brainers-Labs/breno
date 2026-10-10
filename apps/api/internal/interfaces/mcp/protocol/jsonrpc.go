package protocol

import (
	"encoding/json"
)

type JSONRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
	ID      interface{}     `json:"id,omitempty"` // Can be string, number, or null
}

type JSONRPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func NewRequest(id interface{}, method string, params interface{}) (*JSONRPCMessage, error) {
	var paramsRaw json.RawMessage
	if params != nil {
		bytes, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		paramsRaw = bytes
	}
	return &JSONRPCMessage{
		JSONRPC: "2.0",
		Method:  method,
		Params:  paramsRaw,
		ID:      id,
	}, nil
}

func NewResponse(id interface{}, result interface{}) (*JSONRPCMessage, error) {
	bytes, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return &JSONRPCMessage{
		JSONRPC: "2.0",
		Result:  bytes,
		ID:      id,
	}, nil
}

func NewErrorResponse(id interface{}, code int, message string, data interface{}) *JSONRPCMessage {
	return &JSONRPCMessage{
		JSONRPC: "2.0",
		Error: &JSONRPCError{
			Code:    code,
			Message: message,
			Data:    data,
		},
		ID: id,
	}
}

// MarshalJSON writes "id": null on a response whose request id could not be
// read (a parse error), as JSON-RPC requires, and omits id on notifications.
func (m JSONRPCMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method,omitempty"`
		Params  json.RawMessage `json:"params,omitempty"`
		Result  json.RawMessage `json:"result,omitempty"`
		Error   *JSONRPCError   `json:"error,omitempty"`
	}
	w := wire{JSONRPC: m.JSONRPC, Method: m.Method, Params: m.Params, Result: m.Result, Error: m.Error}
	if w.JSONRPC == "" {
		w.JSONRPC = "2.0"
	}
	if m.Method != "" && m.ID == nil {
		return json.Marshal(w)
	}
	return json.Marshal(struct {
		wire
		ID interface{} `json:"id"`
	}{w, m.ID})
}
