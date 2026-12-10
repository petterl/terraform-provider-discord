package discord

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceDiscordRulesChannel() *schema.Resource {
	return resourceDiscordCommunityChannel(communityChannelSetting{
		resourceType: "discord_rules_channel",
		attribute:    "rules_channel_id",
		label:        "rules channel",
		description: "Sets the rules channel of a Community-enabled Discord server (the channel " +
			"where rules/guidelines are displayed). The server must have the Community feature enabled.",
	})
}
