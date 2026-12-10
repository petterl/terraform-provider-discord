data "discord_system_channel" "main" {
  server_id = var.server_id
}

output "system_channel_id" {
  value = data.discord_system_channel.main.system_channel_id
}
