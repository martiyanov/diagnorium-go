package edge

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ICoreWebView2Controller4 exposes AllowExternalDrop. The runtime may predate
// Controller4, so QueryInterface failure is non-fatal (page guard remains).
// IID from the WebView2 API review: 97D418D5-A426-4E49-A151-E1A10F327D9E.
var iidICoreWebView2Controller4 = windows.GUID{
	Data1: 0x97D418D5, Data2: 0xA426, Data3: 0x4E49,
	Data4: [8]byte{0xA1, 0x51, 0xE1, 0xA1, 0x0F, 0x32, 0x7D, 0x9E},
}

type iCoreWebView2Controller4 struct {
	vtbl *iCoreWebView2Controller4Vtbl
}

type iCoreWebView2Controller4Vtbl struct {
	QueryInterface       ComProc
	AddRef               ComProc
	Release              ComProc
	_                    [34]uintptr
	PutAllowExternalDrop ComProc
}

func queryController4(controller *ICoreWebView2Controller) (*iCoreWebView2Controller4, bool) {
	var out *iCoreWebView2Controller4
	hr, _, _ := controller.vtbl.QueryInterface.Call(
		uintptr(unsafe.Pointer(controller)),
		uintptr(unsafe.Pointer(&iidICoreWebView2Controller4)),
		uintptr(unsafe.Pointer(&out)),
	)
	if hr != 0 || out == nil {
		return nil, false
	}
	return out, true
}
