package edge

import "unsafe"

// iCoreWebView2NewWindowRequestedEventArgs (WebView2 Win32). Slots 3–8 were
// verified against WebView2.h/Windhawk; the tail order follows the reference:
// get_Uri=3, put_NewWindow=4, get_NewWindow=5, put_Handled=6, get_Handled=7,
// get_IsUserInitiated=8, GetDeferral=9, get_WindowFeatures=10.
// There is no get_Referrer member on this interface.
type _iCoreWebView2NewWindowRequestedEventArgsVtbl struct {
	_IUnknownVtbl
	GetUri             ComProc
	PutNewWindow       ComProc
	GetNewWindow       ComProc
	PutHandled         ComProc
	GetHandled         ComProc
	GetIsUserInitiated ComProc
	GetDeferral        ComProc
	GetWindowFeatures  ComProc
}

type iCoreWebView2NewWindowRequestedEventArgs struct {
	vtbl *_iCoreWebView2NewWindowRequestedEventArgsVtbl
}

var (
	_newWindowArgsVtbl _iCoreWebView2NewWindowRequestedEventArgsVtbl
	_                  = [1]struct{}{}[unsafe.Offsetof(_newWindowArgsVtbl.PutHandled)/unsafe.Sizeof(uintptr(0))-6]
	_                  = [1]struct{}{}[unsafe.Offsetof(_newWindowArgsVtbl.GetIsUserInitiated)/unsafe.Sizeof(uintptr(0))-8]
)
