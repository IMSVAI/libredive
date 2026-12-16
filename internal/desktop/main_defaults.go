package desktop

import (
	"context"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/IMSVAI/libredive/internal/paddock"
)

type mainConfig interface {
	Config(context.Context, string, string, any) (paddock.Snapshot, error)
}

// Only a new main gets these preferences. A reset or harness switch can
// also have an empty session ID, so check the originating action explicitly.
func applyMainDefaults(ctx context.Context, c mainConfig, action string, i *paddock.Instance) {
	if action != "create" || (i.Image != "claude" && i.Image != "codex") {
		return
	}
	for _, field := range []string{"model", "effort"} {
		// Changing the model can change the available effort levels and their IDs.
		s := paddock.Snapshot{ConfigOptions: i.ConfigOptions}
		id := optionID(s, field)
		var opt object
		for _, o := range options(s.ConfigOptions, nil).([]object) {
			if id != "" && o["id"] == id {
				opt = o
				break
			}
		}
		value := mainDefault(i.Image, field, opt["options"])
		if value == "" {
			log.Printf("new %s session: no advertised default for %s", i.Image, field)
			continue
		}
		if opt["currentValue"] == value {
			continue
		}
		next, err := c.Config(ctx, i.Name, id, value)
		if err != nil {
			log.Printf("new %s session: could not apply %s default, keeping harness setting", i.Image, field)
			continue
		}
		if len(next.ConfigOptions) > 0 {
			i.ConfigOptions = next.ConfigOptions
		}
	}
}

// As in imrs-base's setup model picker, compare numeric components in
// advertised names and IDs. Never infer a version from the provider order.
var terraFamily = regexp.MustCompile(`(?i)(^|[^a-z0-9])terra([^a-z0-9]|$)`)
var modelVersion = regexp.MustCompile(`[0-9]+([.-][0-9]+)*`)

func mainDefault(image, field string, raw any) string {
	var best string
	var version []int
	var visit func(any)
	visit = func(raw any) {
		list, _ := raw.([]any)
		for _, entry := range list {
			option, _ := entry.(object)
			value := str(option, "value")
			if value == "" {
				visit(option["options"])
				continue
			}
			name := strings.TrimSpace(str(option, "name"))
			if field == "effort" || image == "claude" {
				want := "low"
				if field == "model" {
					want = "default"
				}
				if strings.EqualFold(value, want) {
					best = value
					return
				}
				label := strings.ToLower(name)
				if best == "" && (label == want || strings.HasPrefix(label, want+" (") || field == "effort" && label == "low thinking") {
					best = value
				}
				continue
			}
			for _, label := range []string{value, name} {
				if !terraFamily.MatchString(label) {
					continue
				}
				var parts []int
				for _, p := range strings.FieldsFunc(modelVersion.FindString(label), func(r rune) bool { return r == '.' || r == '-' }) {
					n, err := strconv.Atoi(p)
					if err != nil {
						parts = nil
						break
					}
					parts = append(parts, n)
				}
				if best == "" || slices.Compare(parts, version) > 0 {
					best = value
					version = parts
				}
			}
		}
	}
	visit(raw)
	return best
}
