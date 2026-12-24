package firefox

import (
	"context"
	"os"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// profileInstallLocation is where Firefox records the add-ons a user installed; built-in ones have other locations.
const profileInstallLocation = "app-profile"

func extractExtensions(_ context.Context, path string, out browser.Collector) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	for _, value := range gjson.GetBytes(data, "addons").Array() {
		if value.Get("location").String() != profileInstallLocation {
			continue
		}

		out.Add(&record.Extension{
			Name:        value.Get("defaultLocale.name").String(),
			ID:          value.Get("id").String(),
			Description: value.Get("defaultLocale.description").String(),
			Version:     value.Get("version").String(),
			HomepageURL: value.Get("defaultLocale.homepageURL").String(),
			Enabled:     value.Get("active").Bool(),
		}, nil)
	}
	return browser.CheckJSON(path, data)
}
