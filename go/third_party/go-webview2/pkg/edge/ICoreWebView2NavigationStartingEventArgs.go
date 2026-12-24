package edge

import "unsafe"

// iCoreWebView2NavigationStartingEventArgs (WebView2 Win32). The vtable order
// is compile-time checked below: get_Uri=3, get_IsUserInitiated=4,
// get_IsRedirected=5, get_RequestHeaders=6, get_Cancel=7, put_Cancel=8,
// get_NavigationId=9. Do not omit GetCancel before PutCancel.
type _iCoreWebView2NavigationStartingEventArgsVtbl struct {
	_IUnknownVtbl
	GetUri             ComProc
	GetIsUserInitiated ComProc
	GetIsRedirected    ComProc
	GetRequestHeaders  ComProc
	GetCancel          ComProc
	PutCancel          ComProc
	GetNavigationId    ComProc
}

type iCoreWebView2NavigationStartingEventArgs struct {
	vtbl *_iCoreWebView2NavigationStartingEventArgsVtbl
}

var (
	_navArgsVtbl _iCoreWebView2NavigationStartingEventArgsVtbl
	_            = [1]struct{}{}[unsafe.Offsetof(_navArgsVtbl.GetCancel)/unsafe.Sizeof(uintptr(0))-7]
	_            = [1]struct{}{}[unsafe.Offsetof(_navArgsVtbl.PutCancel)/unsafe.Sizeof(uintptr(0))-8]
)
