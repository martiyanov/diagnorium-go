package securityscan

import (
	"encoding/json"
	"strings"
)

type certRow struct {
	Store         string `json:"store"`
	Subject       string `json:"subject"`
	Issuer        string `json:"issuer"`
	Thumbprint    string `json:"thumbprint"`
	NotBefore     string `json:"not_before"`
	NotAfter      string `json:"not_after"`
	FriendlyName  string `json:"friendly_name"`
	HasPrivateKey bool   `json:"has_private_key"`
}

type certStoreError struct {
	Store   string `json:"store"`
	Message string `json:"message"`
}

type certOutput struct {
	CurrentUser  json.RawMessage `json:"current_user"`
	LocalMachine json.RawMessage `json:"local_machine"`
	Errors       json.RawMessage `json:"errors"`
}

func decodeCertRows(raw json.RawMessage) ([]certRow, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var rows []certRow
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	var row certRow
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return []certRow{row}, nil
}

func decodeCertErrors(raw json.RawMessage) ([]certStoreError, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var rows []certStoreError
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	var row certStoreError
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return []certStoreError{row}, nil
}
