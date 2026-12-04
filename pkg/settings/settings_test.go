package settings

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

var defaults = Settings{Comments: true, CommentCheck: "off", CommentWorkBits: 18, Analytics: true, AnalyticsKeepDays: 90, UploadMaxMB: 25,
	CacheSeconds: 60, CacheMaxMB: 64, LoginHours: 12}

func raw(m map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range m {
		out[k] = json.RawMessage(v)
	}
	return out
}

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s, err := Open(path, defaults)
	if err != nil {
		t.Fatal(err)
	}
	var seen []Settings
	s.OnChange(func(v Settings) { seen = append(seen, v) })

	if _, err := s.Update(raw(map[string]string{"comments": "false", "login_hours": "48"})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(raw(map[string]string{"login_hours": "0", "comments": "true"})); err == nil {
		t.Fatal("accepted login_hours 0")
	}
	if _, err := s.Update(raw(map[string]string{"nope": "1"})); err == nil {
		t.Fatal("accepted an unknown setting")
	}
	if _, err := s.Update(raw(map[string]string{"analytics_origins": `["https://a.example/x"]`})); err == nil {
		t.Fatal("accepted a path in an origin")
	}
	if g := s.Get(); g.Comments || g.LoginHours != 48 || len(seen) != 2 {
		t.Fatalf("after updates: %+v, %d calls", g, len(seen))
	}

	// a restart reads them back, over new defaults
	d2 := defaults
	d2.CacheSeconds = 5
	s2, err := Open(path, d2)
	if err != nil {
		t.Fatal(err)
	}
	v := s2.View()
	if v.Settings.Comments || v.Settings.LoginHours != 48 || v.Settings.CacheSeconds != 5 ||
		len(v.Changed) != 2 {
		t.Fatalf("reopened: %+v", v)
	}
	if _, err := s2.Update(raw(map[string]string{"comments": "null"})); err != nil {
		t.Fatal(err)
	}
	if v := s2.View(); !v.Settings.Comments || len(v.Changed) != 1 {
		t.Fatalf("reset: %+v", v)
	}
}
