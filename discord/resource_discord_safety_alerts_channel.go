package discord

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceDiscordSafetyAlertsChannel() *schema.Resource {
	return resourceDiscordCommunityChannel(communityChannelSetting{
		resourceType: "discord_safety_alerts_channel",
		attribute:    "safety_alerts_channel_id",
		label:        "safety alerts channel",
		description: "Sets the safety alerts channel of a Community-enabled Discord server (the channel " +
			"where Discord sends safety notices, such as raid alerts, to server admins and moderators). " +
			"The server must have the Community feature enabled. Destroying the resource unsets the " +
			"setting, which Discord allows for this channel.",
		clearable: true,
	})
}
