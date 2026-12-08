package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed mygo.json
var mygoManifestJSON []byte

//go:embed llms.txt
var llmsTxt string

var version = readManifestVersion()

func readManifestVersion() string {
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoManifestJSON, &manifest); err == nil {
		if v := strings.TrimSpace(manifest.Version); v != "" {
			return v
		}
	}
	return "0.2.0"
}
