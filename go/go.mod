module github.com/martiyanov/diagnorium-go

go 1.27.4

require (
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	github.com/lxn/walk v0.0.0-20210112085537-c389da54e794
	github.com/yusufpapurcu/wmi v1.2.4
	golang.org/x/sys v0.51.0
)

require (
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/lxn/win v0.0.0-20210218163916-a377121e959e // indirect
	gopkg.in/Knetic/govaluate.v3 v3.0.0 // indirect
)

replace github.com/jchv/go-webview2 => ./third_party/go-webview2
