resource "discord_emoji" "elk" {
  server_id = var.server_id
  name      = "elk"
  file      = "${path.module}/emojis/elk.png"
}
