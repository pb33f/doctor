// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"strings"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// collectCatalogContentPages returns the guides of a directory build and its
// home content (the docs folder top-level _index.md), when there is one.
// Pages render before the API models are built. An operation embed finds its
// operation in an index read from the catalog specs, only when a page has one.
func (ap *AggregatePrintingPress) collectCatalogContentPages(catalog *ppmodel.CatalogSite) ([]*ppmodel.ContentPage, *ppmodel.ContentPage) {
	if ap == nil || ap.config == nil {
		return nil, nil
	}
	root := strings.TrimSpace(ap.config.ScanRoot)
	if root == "" {
		return nil, nil
	}
	kind := ap.resolveSiteKind(catalog)
	pp := &PrintingPress{
		engineConfig: &pressEngineConfig{
			ContentDiscoveryEnabled: true,
			GuidesFromDocsOnly:      ap.config.GuidesFromDocsOnly,
			DirectoryURLs:           ap.directoryURLs(kind),
			DirectoryLinks:          ap.directoryLinks(kind),
			ContentBasePath:         root,
			Logger:                  ap.config.Logger,
		},
		site: &ppmodel.Site{AppURL: ap.config.AppURL},
	}
	if stack, err := ap.themeStack(); err == nil {
		pp.contentTheme = stack
	}
	ap.embedHashes = make(map[string]string)
	pp.operations = newCatalogOperationIndex(root, catalog, pp.warnContentPage, ap.embedHashes)
	pages, _ := pp.resolveContentPagesForSite(kind.IsDocs())
	return splitContentHome(pages)
}
