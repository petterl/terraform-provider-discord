resource "discord_text_channel" "mod_alerts" {
  name      = "mod-alerts"
  server_id = var.server_id
}

resource "discord_safety_alerts_channel" "alerts" {
  server_id                = var.server_id
  safety_alerts_channel_id = discord_text_channel.mod_alerts.id
}
