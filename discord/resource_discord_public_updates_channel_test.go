package discord

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// Note: the test server (DISCORD_TEST_SERVER_ID) must have the Community
// feature enabled, otherwise the resource refuses to set the channel.
func TestAccResourceDiscordPublicUpdatesChannel(t *testing.T) {
	testServerID := os.Getenv("DISCORD_TEST_SERVER_ID")
	if testServerID == "" {
		t.Skip("DISCORD_TEST_SERVER_ID envvar must be set for acceptance tests")
	}

	name := "discord_public_updates_channel.example"
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceDiscordPublicUpdatesChannel(testServerID, "discord_text_channel.test_updates_a"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "server_id", testServerID),
					resource.TestCheckResourceAttrSet(name, "public_updates_channel_id"),
				),
			},
			{
				Config: testAccResourceDiscordPublicUpdatesChannel(testServerID, "discord_text_channel.test_updates_b"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "public_updates_channel_id"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccResourceDiscordPublicUpdatesChannel(serverID, channelRef string) string {
	return fmt.Sprintf(`
	resource "discord_text_channel" "test_updates_a" {
	  server_id                = "%[1]s"
	  name                     = "terraform-test-updates-a"
	  sync_perms_with_category = false
	}

	resource "discord_text_channel" "test_updates_b" {
	  server_id                = "%[1]s"
	  name                     = "terraform-test-updates-b"
	  sync_perms_with_category = false
	}

	resource "discord_public_updates_channel" "example" {
	  server_id        = "%[1]s"
	  public_updates_channel_id = %[2]s.id
	}`, serverID, channelRef)
}
