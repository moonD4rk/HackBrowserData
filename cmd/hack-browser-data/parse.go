package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
)

// all is -b's and -c's default; an empty -b means the same, as leaving the flag out does.
const all = "all"

func browserNames(browsers []browser.Browser) string {
	names := make([]string, len(browsers))
	for i, listed := range browsers {
		names[i] = listed.Name
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func categoryNames() string {
	return strings.Join(category.Names(), ",")
}

func formatNames() string {
	return strings.Join(export.FormatNames(), "|")
}

// parseBrowsers selects from the browsers a command can read. They come back in table order, each once, because that
// is the output's order.
func parseBrowsers(text string, available []browser.Browser) ([]browser.Browser, error) {
	names, err := parseBrowserNames(text)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return available, nil
	}
	named := make(map[string]bool, len(names))
	for _, name := range names {
		named[name] = true
	}
	var selected []browser.Browser
	for _, listed := range available {
		if named[listed.Name] {
			selected = append(selected, listed)
			delete(named, listed.Name)
		}
	}
	for _, name := range names {
		if named[name] {
			return nil, fmt.Errorf("%s, available: %s|%s", unavailableReason(name), all, browserNames(available))
		}
	}
	return selected, nil
}

// unavailableReason tells a browser that only this command cannot read from a name this OS's table does not have.
func unavailableReason(name string) string {
	for _, supported := range browser.Supported() {
		if supported.Name == name {
			return fmt.Sprintf("%q is not a Chromium-based browser", name)
		}
	}
	return fmt.Sprintf("unknown browser %q", name)
}

// parseBrowserNames returns no name for all of them.
func parseBrowserNames(text string) ([]string, error) {
	if text = strings.TrimSpace(text); text == "" || strings.EqualFold(text, all) {
		return nil, nil
	}
	names := splitNames(text)
	if len(names) == 0 {
		return nil, errors.New("no browsers specified")
	}
	return names, nil
}

// parseCategories keeps a repeated category once, or its records would be exported twice.
func parseCategories(text string) ([]category.Category, error) {
	if strings.EqualFold(strings.TrimSpace(text), all) {
		return category.All(), nil
	}
	var categories []category.Category
	added := make(map[category.Category]bool)
	for _, name := range splitNames(text) {
		dataCategory, err := category.Parse(name)
		if err != nil {
			return nil, fmt.Errorf("%w, available: %s|%s", err, all, categoryNames())
		}
		if !added[dataCategory] {
			added[dataCategory] = true
			categories = append(categories, dataCategory)
		}
	}
	if len(categories) == 0 {
		return nil, errors.New("no categories specified")
	}
	return categories, nil
}

func splitNames(text string) []string {
	var names []string
	for _, name := range strings.Split(text, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func parseFormat(text string) (export.Format, error) {
	format, err := export.ParseFormat(strings.ToLower(strings.TrimSpace(text)))
	if err != nil {
		return format, fmt.Errorf("%w, available: %s", err, formatNames())
	}
	return format, nil
}

func parseStorageLimit(text string) (int, error) {
	limit, err := strconv.ParseInt(text, 0, strconv.IntSize)
	if err != nil {
		return 0, err
	}
	if limit < 0 {
		return 0, errors.New("must be 0, which means unlimited, or more")
	}
	return int(limit), nil
}
