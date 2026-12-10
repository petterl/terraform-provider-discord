package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// A forum configured with default_sort_order = 0 ("latest activity") must send
// the 0. GetOk treats a zero as unset, so it was never sent: a new forum kept
// Discord's null, and a forum once switched to 1 could not be switched back,
// while the plan showed no change.
func TestForumChannelPatchSendsZeroSettings(t *testing.T) {
	var body map[string]json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"id":"42","type":15,"default_sort_order":0,"default_forum_layout":0}`))
	}))
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	cfg := &Config{Token: "Bot bot-token", HTTPClient: &http.Client{Transport: rerouteTransport{target}}}
	c, err := cfg.Client("test")
	if err != nil {
		t.Fatal(err)
	}

	d := schema.TestResourceDataRaw(t, resourceDiscordForumChannel().Schema, map[string]interface{}{
		"server_id":            "10",
		"name":                 "forum",
		"default_sort_order":   0,
		"default_forum_layout": 0,
	})
	if err := applyForumChannelPatch(context.Background(), c.Session, "42", d, false); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"default_sort_order", "default_forum_layout"} {
		if got := string(body[key]); got != "0" {
			t.Errorf("%s sent as %q, want 0", key, got)
		}
	}
}

// Leaving the settings out of the configuration must still leave them out of
// the request, so Discord's own value is kept.
func TestForumChannelPatchOmitsUnsetSettings(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceDiscordForumChannel().Schema, map[string]interface{}{
		"server_id": "10",
		"name":      "forum",
	})
	patch, _, err := buildForumChannelPatch(d, false)
	if err != nil {
		t.Fatal(err)
	}
	if patch.DefaultSortOrder != nil || patch.DefaultForumLayout != nil {
		t.Errorf("unset settings were sent: sort=%v layout=%v", patch.DefaultSortOrder, patch.DefaultForumLayout)
	}
}
