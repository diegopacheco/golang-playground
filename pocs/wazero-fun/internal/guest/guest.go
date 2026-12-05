package guest

import _ "embed"

//go:embed guest.wasm
var Wasm []byte

//go:embed sum.wasm
var Sum []byte
