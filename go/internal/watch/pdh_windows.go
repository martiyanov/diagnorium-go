//go:build windows

package watch

import (
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modPdh              = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery    = modPdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglish   = modPdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollect      = modPdh.NewProc("PdhCollectQueryData")
	procPdhGetFormatted = modPdh.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery   = modPdh.NewProc("PdhCloseQuery")
)

const pdhFmtDouble = 0x00000200

// pdhFmtCounterValue mirrors the x64 ABI layout of PDH_FMT_COUNTERVALUE:
// DWORD CStatus; 4 bytes padding; union { double doubleValue; ... }.
type pdhFmtCounterValue struct {
	CStatus     uint32
	_           uint32
	DoubleValue float64
}

// pdhSample holds the optional disk/ memory performance counters. A nil field
// means "PDH did not return a valid value"; it is not a measured zero.
type pdhSample struct {
	DiskLatencyMs        *float64
	DiskQueue            *float64
	DiskReadBytesPerSec  *float64
	DiskWriteBytesPerSec *float64
	PagesInputPerSec     *float64
}

type pdhQuery struct {
	query    uintptr
	counters map[string]uintptr
	warmed   bool
	lastErr  string
}

func newPDHQuery() *pdhQuery {
	p := &pdhQuery{counters: map[string]uintptr{}}
	if err := p.open(); err != nil {
		p.lastErr = err.Error()
	}
	return p
}

func (p *pdhQuery) open() error {
	if p.query != 0 {
		return nil
	}
	var q uintptr
	rc, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q)))
	if rc != 0 {
		return fmt.Errorf("%s", trf("PdhOpenQuery: код %d", "PdhOpenQuery: code %d", rc))
	}
	p.query = q
	paths := map[string]string{
		"latency": `\PhysicalDisk(_Total)\Avg. Disk sec/Transfer`,
		"queue":   `\PhysicalDisk(_Total)\Current Disk Queue Length`,
		"read":    `\PhysicalDisk(_Total)\Disk Read Bytes/sec`,
		"write":   `\PhysicalDisk(_Total)\Disk Write Bytes/sec`,
		"pages":   `\Memory\Pages Input/sec`,
	}
	for key, path := range paths {
		pth, err := windows.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		var h uintptr
		rc, _, _ := procPdhAddEnglish.Call(p.query, uintptr(unsafe.Pointer(pth)), 0, uintptr(unsafe.Pointer(&h)))
		if rc == 0 && h != 0 {
			p.counters[key] = h
		}
	}
	p.warmed = false
	if len(p.counters) == 0 {
		p.lastErr = tr("PDH: ни один счётчик не добавлен", "PDH: no counter was added")
	} else {
		p.lastErr = ""
	}
	return nil
}

func (p *pdhQuery) reset() {
	p.close()
	_ = p.open()
}

func (p *pdhQuery) close() {
	if p.query != 0 {
		_, _, _ = procPdhCloseQuery.Call(p.query)
		p.query = 0
	}
	p.counters = map[string]uintptr{}
	p.warmed = false
}

func valuePtr(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

// collect adds one PDH sample. The first call after open/reset is a warm-up:
// rate counters need two samples, so it returns nil values rather than fake 0.
func (p *pdhQuery) collect() pdhSample {
	var out pdhSample
	if p.query == 0 {
		return out
	}
	rc, _, _ := procPdhCollect.Call(p.query)
	if rc != 0 {
		p.lastErr = trf("PdhCollectQueryData: код %d", "PdhCollectQueryData: code %d", rc)
		return out
	}
	if !p.warmed {
		p.warmed = true
		return out
	}
	get := func(key string) *float64 {
		h := p.counters[key]
		if h == 0 {
			return nil
		}
		var val pdhFmtCounterValue
		rc, _, _ := procPdhGetFormatted.Call(h, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&val)))
		if rc != 0 || val.CStatus != 0 {
			return nil
		}
		return valuePtr(val.DoubleValue)
	}
	if v := get("latency"); v != nil {
		ms := *v * 1000 // PDH reports seconds for Avg. Disk sec/Transfer
		out.DiskLatencyMs = valuePtr(ms)
	}
	out.DiskQueue = get("queue")
	out.DiskReadBytesPerSec = get("read")
	out.DiskWriteBytesPerSec = get("write")
	out.PagesInputPerSec = get("pages")
	return out
}
