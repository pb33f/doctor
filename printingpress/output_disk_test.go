// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

// Tests of a single writer use the disk.
var (
	newLLMShardWriter           = onDisk.newLLMShardWriter
	openBufferedTextFile        = onDisk.openBufferedTextFile
	removeLLMMonolithFiles      = onDisk.removeLLMMonolithFiles
	removeLLMShardFiles         = onDisk.removeLLMShardFiles
	updateContentState          = onDisk.updateContentState
	writeBufferedTextFile       = onDisk.writeBufferedTextFile
	writeContentPageAssets      = onDisk.writeContentPageAssets
	writeHostedArtifactContract = onDisk.writeHostedArtifactContract
	writeIconSheet              = onDisk.writeIconSheet
	writeJSONFile               = onDisk.writeJSONFile
	writeLLMMarkdownFiles       = onDisk.writeLLMMarkdownFiles
	writeSiteStyles             = onDisk.writeSiteStyles
	writeThemeAssets            = onDisk.writeThemeAssets
)
