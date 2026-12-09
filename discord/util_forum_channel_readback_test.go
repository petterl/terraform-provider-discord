package discord

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Discord assigns tag IDs. The forum PATCH must put them in state at once, or
// a discord_thread created in the same apply sends applied_tags = [""] and is
// rejected with 50035 "Value \"\" is not snowflake" (seen when building a new
// server from scratch).
func TestForumChannelPatchReadsTagIDsBack(t *testing.T) {
	var patched bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v9/channels/42" {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusTeapot)
			return
		}
		patched = true
		fmt.Fprint(w, `{"id":"42","type":15,"available_tags":[
			{"id":"111","name":"Information","moderated":false,"emoji_id":null,"emoji_name":"📢"},
			{"id":"112","name":"Viktigt","moderated":true,"emoji_id":null,"emoji_name":"⚠️"}]}`)
	}))
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	cfg := &Config{Token: "Bot bot-token", HTTPClient: &http.Client{Transport: rerouteTransport{target}}}
	c, err := cfg.Client("test")
	if err != nil {
		t.Fatal(err)
	}

	d := schema.TestResourceDataRaw(t, resourceDiscordForumChannel().Schema, map[string]interface{}{
		"server_id": "10",
		"name":      "forum",
		"available_tags": []interface{}{
			map[string]interface{}{"name": "Information", "emoji_name": "📢"},
			map[string]interface{}{"name": "Viktigt", "moderated": true, "emoji_name": "⚠️"},
		},
	})
	if got := d.Get("available_tags.0.id").(string); got != "" {
		t.Fatalf("precondition: tag id should be empty before the PATCH, got %q", got)
	}

	if err := applyForumChannelPatch(context.Background(), c.Session, "42", d, false); err != nil {
		t.Fatal(err)
	}
	if !patched {
		t.Fatal("no PATCH was sent")
	}
	for i, want := range []string{"111", "112"} {
		if got := d.Get(fmt.Sprintf("available_tags.%d.id", i)).(string); got != want {
			t.Errorf("available_tags.%d.id = %q, want %q", i, got, want)
		}
	}
}
