package wincollect

import (
	"errors"
	"reflect"
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func TestWorkerEnvelopeRoundTrip(t *testing.T) {
	want := reportmodel.System{Manufacturer: "Test", Model: "Test Book"}
	data, err := MakeWorkerEnvelope("system.model", want, nil)
	if err != nil {
		t.Fatal(err)
	}
	env, err := DecodeWorkerEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	if !env.OK || env.ID != "system.model" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	got, err := DecodeModuleValue(env.ID, env.Value)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestWorkerEnvelopeFailure(t *testing.T) {
	data, err := MakeWorkerEnvelope("cpu.summary", nil, errors.New("boom"))
	if err != nil {
		t.Fatal(err)
	}
	env, err := DecodeWorkerEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	if env.OK || env.Error != "boom" || len(env.Value) != 0 {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}

func TestWorkerDecodeUnknownModule(t *testing.T) {
	if _, err := DecodeModuleValue("no.such.module", []byte(`{}`)); err == nil {
		t.Fatal("unknown module id must fail")
	}
}
