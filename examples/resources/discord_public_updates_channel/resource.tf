resource "discord_text_channel" "updates" {
  name      = "community-updates"
  server_id = var.server_id
}

resource "discord_public_updates_channel" "updates" {
  server_id                 = var.server_id
  public_updates_channel_id = discord_text_channel.updates.id
}
