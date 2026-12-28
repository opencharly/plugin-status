package status

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheRepositorySaysWhatThePluginDescribes(t *testing.T) {
	plugintest.Repository(t, plugintest.Start(t, "./cmd/serve", nil))
}

func TestTheArguments(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#StatusSubcommand.argument": {
		`{}`:                              true,
		`{deployment: ["web", "web.db"]}`: true,
		`{deployment: ["Not A Name"]}`:    false,
		`{all: true}`:                     false,
	}})
}
