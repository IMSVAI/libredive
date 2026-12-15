package app

import "context"

func (m *mock) EnsureGeneral(ctx context.Context, preferred string) (Instance, error) {
	m.Lock()
	defer m.Unlock()
	for _, r := range m.rooms {
		if r.Channel && r.Title == "general" {
			if preferred != "" {
				r.Image = preferred
				r.ConfigOptions = config(preferred)
			}
			if len(r.log) == 0 {
				r.add(Event{Type: "assistant", Text: "Welcome to libredive! What would you like to do first?"})
			}
			return r.Instance, nil
		}
	}
	return Instance{}, nil
}
