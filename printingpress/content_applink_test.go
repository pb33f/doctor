// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"testing"

	"github.com/pb33f/testify/assert"
)

func TestShortcodeData_AppLinkJoinsTheSiteAppURL(t *testing.T) {
	data := &ShortcodeData{appURL: "https://app.example.com/"}
	assert.Equal(t, "https://app.example.com/#agent", data.AppLink("#agent"))
	assert.Equal(t, "https://app.example.com/settings", data.AppLink("/settings"))
	assert.Equal(t, "https://app.example.com/", data.AppLink(""))
	assert.Equal(t, "https://other.example.com/x", data.AppLink("https://other.example.com/x"), "an absolute link stays as it is")

	none := &ShortcodeData{}
	assert.Empty(t, none.AppLink("#agent"), "with no appURL a template draws no link")
	assert.Equal(t, "https://other.example.com/x", none.AppLink("https://other.example.com/x"))
}
