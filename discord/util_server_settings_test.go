package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// recordedRequest is one request the fake Discord received.
type recordedRequest struct {
	Method string
	Path   string
	Body   map[string]json.RawMessage
}

// fakeGuildAPI answers every request with a fixed body per "METHOD path" and
// records what it was sent.
type fakeGuildAPI struct {
	mu        sync.Mutex
	responses map[string]string
	requests  []recordedRequest
}

func (f *fakeGuildAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v9")
	raw, _ := io.ReadAll(r.Body)
	var body map[string]json.RawMessage
	json.Unmarshal(raw, &body)
	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{r.Method, path, body})
	f.mu.Unlock()
	resp, ok := f.responses[r.Method+" "+path]
	if !ok {
		http.Error(w, "unexpected "+r.Method+" "+path, http.StatusTeapot)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, resp)
}

// only returns the single request with the given method, failing otherwise.
func (f *fakeGuildAPI) only(t *testing.T, method string) recordedRequest {
	t.Helper()
	var found []recordedRequest
	for _, r := range f.requests {
		if r.Method == method {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want exactly one %s, got %d: %+v", method, len(found), f.requests)
	}
	return found[0]
}

func newFakeGuildContext(t *testing.T, responses map[string]string) (*Context, *fakeGuildAPI) {
	t.Helper()
	fake := &fakeGuildAPI{responses: responses}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	cfg := &Config{Token: "Bot bot-token", HTTPClient: &http.Client{Transport: rerouteTransport{target}}}
	c, err := cfg.Client("test")
	if err != nil {
		t.Fatal(err)
	}
	return c, fake
}

const communityGuildJSON = `{"id":"10","name":"g","features":["COMMUNITY","NEWS","INVITES_DISABLED"],
	"rules_channel_id":"20","public_updates_channel_id":"21","safety_alerts_channel_id":null}`

// discordgo has no safety_alerts_channel_id, so the Community channel
// settings go as raw JSON. The PATCH must carry the field and the server's
// whole feature list, or Discord switches the missing features off.
func TestSafetyAlertsChannelSetsFieldAndKeepsFeatures(t *testing.T) {
	c, fake := newFakeGuildContext(t, map[string]string{
		"GET /guilds/10":   communityGuildJSON,
		"PATCH /guilds/10": communityGuildJSON,
	})
	r := resourceDiscordSafetyAlertsChannel()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"server_id":                "10",
		"safety_alerts_channel_id": "30",
	})
	if diags := r.CreateContext(context.Background(), d, c); diags.HasError() {
		t.Fatal(diags)
	}
	patch := fake.only(t, http.MethodPatch)
	if got := string(patch.Body["safety_alerts_channel_id"]); got != `"30"` {
		t.Errorf("safety_alerts_channel_id sent as %s, want \"30\"", got)
	}
	if got := string(patch.Body["features"]); got != `["COMMUNITY","NEWS","INVITES_DISABLED"]` {
		t.Errorf("features sent as %s", got)
	}
	// The fake still answers null: read back as unset.
	if got := d.Get("safety_alerts_channel_id").(string); got != "" {
		t.Errorf("read back %q, want empty for null", got)
	}
}

// Destroying the safety alerts channel unsets it; the rules channel cannot be
// unset and is only dropped from state.
func TestCommunityChannelDeleteClearsOnlyClearable(t *testing.T) {
	for _, tc := range []struct {
		name      string
		resource  *schema.Resource
		attribute string
		wantPatch bool
	}{
		{"safety alerts", resourceDiscordSafetyAlertsChannel(), "safety_alerts_channel_id", true},
		{"rules", resourceDiscordRulesChannel(), "rules_channel_id", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, fake := newFakeGuildContext(t, map[string]string{"PATCH /guilds/10": communityGuildJSON})
			d := schema.TestResourceDataRaw(t, tc.resource.Schema, map[string]interface{}{
				"server_id": "10", tc.attribute: "30",
			})
			d.SetId("10")
			if diags := tc.resource.DeleteContext(context.Background(), d, c); diags.HasError() {
				t.Fatal(diags)
			}
			if !tc.wantPatch {
				if len(fake.requests) != 0 {
					t.Fatalf("want no request, got %+v", fake.requests)
				}
				return
			}
			if got := string(fake.only(t, http.MethodPatch).Body[tc.attribute]); got != "null" {
				t.Errorf("%s sent as %s, want null", tc.attribute, got)
			}
		})
	}
}

// discordgo's GuildParams drops a zero system_channel_flags and an empty
// system_channel_id, so neither "suppress nothing" nor "no system channel"
// reached Discord.
func TestSystemChannelSendsZeroFlagsAndClears(t *testing.T) {
	guild := `{"id":"10","system_channel_id":"40","system_channel_flags":0}`
	c, fake := newFakeGuildContext(t, map[string]string{
		"GET /guilds/10":   guild,
		"PATCH /guilds/10": guild,
	})
	r := resourceDiscordSystemChannel()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"server_id":            "10",
		"system_channel_id":    "40",
		"system_channel_flags": 0,
	})
	if diags := r.CreateContext(context.Background(), d, c); diags.HasError() {
		t.Fatal(diags)
	}
	if got := string(fake.only(t, http.MethodPatch).Body["system_channel_flags"]); got != "0" {
		t.Errorf("system_channel_flags sent as %q, want 0", got)
	}

	fake.requests = nil
	if diags := r.DeleteContext(context.Background(), d, c); diags.HasError() {
		t.Fatal(diags)
	}
	if got := string(fake.only(t, http.MethodPatch).Body["system_channel_id"]); got != "null" {
		t.Errorf("delete sent system_channel_id as %q, want null", got)
	}
}

// A new discord_managed_server applies its settings at once instead of on the
// next apply, preferred_locale among them.
func TestManagedServerCreateAppliesSettings(t *testing.T) {
	guild := `{"id":"10","name":"WSJ","description":"d","preferred_locale":"sv-SE","verification_level":3}`
	c, fake := newFakeGuildContext(t, map[string]string{
		"GET /guilds/10":   guild,
		"PATCH /guilds/10": guild,
	})
	r := resourceDiscordManagedServer()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"server_id":          "10",
		"name":               "WSJ",
		"description":        "d",
		"preferred_locale":   "sv-SE",
		"verification_level": 3,
	})
	if diags := r.CreateContext(context.Background(), d, c); diags.HasError() {
		t.Fatal(diags)
	}
	patch := fake.only(t, http.MethodPatch)
	for key, want := range map[string]string{"name": `"WSJ"`, "description": `"d"`, "preferred_locale": `"sv-SE"`} {
		if got := string(patch.Body[key]); got != want {
			t.Errorf("%s sent as %s, want %s", key, got, want)
		}
	}
	if got := d.Get("preferred_locale").(string); got != "sv-SE" {
		t.Errorf("preferred_locale read back as %q", got)
	}
}

func TestEmojiImageChange(t *testing.T) {
	for _, tc := range []struct {
		name          string
		isNew         bool
		old, new      string
		set, forceNew bool
	}{
		{"new emoji takes the hash", true, "", "a", true, false},
		{"imported emoji adopts the image", false, "", "a", true, false},
		{"same image", false, "a", "a", false, false},
		{"other image replaces", false, "a", "b", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set, forceNew := emojiImageChange(tc.isNew, tc.old, tc.new)
			if set != tc.set || forceNew != tc.forceNew {
				t.Errorf("got set=%v forceNew=%v, want set=%v forceNew=%v", set, forceNew, tc.set, tc.forceNew)
			}
		})
	}
}

func TestEmojiCreateSendsDataURIAndEditSendsEmptyRoles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "elk.png")
	if err := os.WriteFile(path, []byte("\x89PNG fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	emoji := `{"id":"50","name":"elk","roles":[],"animated":false}`
	c, fake := newFakeGuildContext(t, map[string]string{
		"POST /guilds/10/emojis":     emoji,
		"GET /guilds/10/emojis/50":   emoji,
		"PATCH /guilds/10/emojis/50": emoji,
	})
	r := resourceDiscordEmoji()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"server_id": "10",
		"name":      "elk",
		"file":      path,
	})
	if diags := r.CreateContext(context.Background(), d, c); diags.HasError() {
		t.Fatal(diags)
	}
	var image string
	json.Unmarshal(fake.only(t, http.MethodPost).Body["image"], &image)
	if !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Errorf("image sent as %.40q, want a PNG data URI", image)
	}
	if d.Id() != "50" {
		t.Errorf("id = %q, want 50", d.Id())
	}

	// Unsetting the roles must send an empty list, which opens the emoji to
	// everyone; GuildEmojiEdit's omitempty would drop it.
	body, _ := json.Marshal(emojiEditParams(d))
	if got := string(body); got != `{"name":"elk","roles":[]}` {
		t.Errorf("edit body = %s, want roles as []", got)
	}
}
