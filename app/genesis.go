package app

import "encoding/json"

// GenesisState is the initial application state, keyed by module name.
type GenesisState map[string]json.RawMessage
