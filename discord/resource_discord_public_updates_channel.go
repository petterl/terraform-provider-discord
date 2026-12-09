package discord

import (
	"github.com/bwmarrin/discordgo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceDiscordPublicUpdatesChannel() *schema.Resource {
	return resourceDiscordCommunityChannel(communityChannelSetting{
		resourceType: "discord_public_updates_channel",
		attribute:    "public_updates_channel_id",
		label:        "community updates channel",
		description: "Sets the community updates channel of a Community-enabled Discord server (the channel " +
			"where Discord sends notices to server admins and moderators). The server must have the " +
			"Community feature enabled.",
		get: func(g *discordgo.Guild) string { return g.PublicUpdatesChannelID },
		set: func(p *discordgo.GuildParams, id string) { p.PublicUpdatesChannelID = id },
	})
}
