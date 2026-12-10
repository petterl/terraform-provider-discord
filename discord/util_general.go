package discord

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func parseTwoIds(id string) (string, string, error) {
	parts := strings.SplitN(id, ":", 2)

	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("unexpected format of ID (%s), expected attribute1:attribute2", id)
	}

	return parts[0], parts[1], nil
}

// Helper function for generating a two part ID
func generateTwoPartId(one string, two string) string {
	return fmt.Sprintf("%s:%s", one, two)
}

func parseThreeIds(id string) (string, string, string, error) {
	parts := strings.SplitN(id, ":", 3)

	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", fmt.Errorf("unexpected format of ID (%s), expected attribute1:attribute2:attriburte3", id)
	}

	return parts[0], parts[1], parts[2], nil
}

func generateThreePartId(one string, two string, three string) string {
	return fmt.Sprintf("%s:%s:%s", one, two, three)
}

// configuredInt returns an integer attribute and whether the configuration
// sets it. Unlike GetOk it reports a configured zero as set: GetOk treats 0 as
// unset, so a setting whose meaningful value is 0 (a forum's "latest
// activity" sort order, for one) was never sent, and the plan still showed no
// change because the zero in state matched the zero in config.
func configuredInt(d *schema.ResourceData, key string) (int, bool) {
	if raw := d.GetRawConfig(); !raw.IsNull() {
		if raw.GetAttr(key).IsNull() {
			return 0, false
		}
		return d.Get(key).(int), true
	}
	// No raw configuration, as in unit tests built with TestResourceDataRaw.
	//nolint:staticcheck // GetOkExists is right for a top-level primitive.
	v, ok := d.GetOkExists(key)
	if !ok {
		return 0, false
	}
	return v.(int), true
}
