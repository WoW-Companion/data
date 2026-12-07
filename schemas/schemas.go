// Package schemas embeds the JSON Schemas for the published files.
package schemas

import _ "embed"

// Manifest is the JSON Schema for a dataset manifest.
//
//go:embed manifest.schema.json
var Manifest []byte

// QuestieManifest is the JSON Schema for the manifest of the QuestieDB Forever copy, which is
// published apart from the dataset and is GPL-3.0.
//
//go:embed questie-manifest.schema.json
var QuestieManifest []byte
