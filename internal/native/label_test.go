package native_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/busypeopleapp/desktop/internal/native"
)

func TestTrayLabel(t *testing.T) {
	assert.Equal(t, "3", native.TrayLabel("3", native.StatusOnline), "no dot online")
	assert.Empty(t, native.TrayLabel("", native.StatusOnline))

	for status, want := range map[native.Status]string{
		native.StatusAway: "#F59E0B",
		native.StatusDND:  "#EF4444",
	} {
		parts, err := native.ParseTrayLabel(native.TrayLabel("12", status))
		require.NoError(t, err)
		assert.Equal(t, []application.SystemTrayLabelPart{
			{Text: "●", FgColor: want},
			{Text: " 12"},
		}, parts, status)

		parts, err = native.ParseTrayLabel(native.TrayLabel("", status))
		require.NoError(t, err)
		assert.Equal(t, []application.SystemTrayLabelPart{{Text: "●", FgColor: want}}, parts, "no count")
	}
}

func TestParseTrayLabel(t *testing.T) {
	parts, err := native.ParseTrayLabel("a\033[1mb\033[38;2;1;2;300mc\033[38;2;0;255;16md\033[0m")
	require.NoError(t, err)
	assert.Equal(t, []application.SystemTrayLabelPart{
		{Text: "a"},
		{Text: "b"},
		{Text: "c"},
		{Text: "d", FgColor: "#00FF10"},
	}, parts, "other escapes and bad colors dropped")

	parts, err = native.ParseTrayLabel("x\033[38;2;1")
	require.NoError(t, err)
	assert.Equal(t, []application.SystemTrayLabelPart{{Text: "x\033[38;2;1"}}, parts, "unfinished escape kept")
}
