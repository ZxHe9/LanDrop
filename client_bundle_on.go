//go:build withclient

package main

import _ "embed"

//go:embed client/LanDrop.exe
var windowsClient []byte
