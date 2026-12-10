provider "discord" {
  token = var.discord_token
}

data "discord_local_image" "logo" {
  file = "logo.png"
}

resource "discord_managed_server" "my_server" {
  server_id                     = var.server_id
  name                          = "My Awesome Server"
  default_message_notifications = 1
  icon_data_uri                 = data.discord_local_image.logo.data_uri
}
