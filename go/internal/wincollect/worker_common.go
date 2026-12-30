package wincollect

import (
	"encoding/json"
	"fmt"

	"github.com/martiyanov/diagnorium-go/internal/battery"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// WorkerEnvelope is written by the short-lived worker process. It never
// becomes part of the final report JSON.
type WorkerEnvelope struct {
	ID    string          `json:"id"`
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

func MakeWorkerEnvelope(id string, value any, runErr error) ([]byte, error) {
	env := WorkerEnvelope{ID: id, OK: runErr == nil}
	if runErr != nil {
		env.Error = runErr.Error()
		return json.Marshal(env)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		env.OK = false
		env.Error = err.Error()
		return json.Marshal(env)
	}
	env.Value = raw
	return json.Marshal(env)
}

func DecodeWorkerEnvelope(data []byte) (WorkerEnvelope, error) {
	var env WorkerEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return env, err
	}
	if env.ID == "" {
		return env, fmt.Errorf("worker envelope has no module id")
	}
	return env, nil
}

func decodeInto[T any](raw json.RawMessage) (any, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}

// DecodeModuleValue maps a worker's raw JSON value back to the concrete type
// expected by Apply.
func DecodeModuleValue(id string, raw json.RawMessage) (any, error) {
	switch id {
	case "system.model":
		return decodeInto[reportmodel.System](raw)
	case "bios.summary":
		return decodeInto[reportmodel.BIOS](raw)
	case "os.summary":
		return decodeInto[reportmodel.OS](raw)
	case "cpu.summary":
		return decodeInto[reportmodel.CPU](raw)
	case "memory.usage":
		return decodeInto[reportmodel.Memory](raw)
	case "gpu.summary":
		return decodeInto[[]reportmodel.GPU](raw)
	case "volumes.summary":
		return decodeInto[[]reportmodel.Volume](raw)
	case "storage.health":
		return decodeInto[[]reportmodel.Disk](raw)
	case "startup.inventory":
		return decodeInto[reportmodel.Startup](raw)
	case "processes.snapshot":
		return decodeInto[reportmodel.Processes](raw)
	case "events.summary":
		return decodeInto[reportmodel.Events](raw)
	case "drivers.display_net":
		return decodeInto[[]reportmodel.Driver](raw)
	case "security.antivirus":
		return decodeInto[[]reportmodel.Antivirus](raw)
	case "thermal.acpi":
		return decodeInto[reportmodel.Thermal](raw)
	case "cleanup.sizes":
		return decodeInto[[]reportmodel.CleanupItem](raw)
	case "battery.health":
		return decodeInto[battery.Result](raw)
	default:
		return nil, fmt.Errorf("unknown module id %q", id)
	}
}
