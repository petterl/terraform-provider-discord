package discord

import (
	"github.com/bwmarrin/discordgo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"golang.org/x/net/context"
)

func resourceDiscordSystemChannel() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSystemChannelCreate,
		ReadContext:   resourceSystemChannelRead,
		UpdateContext: resourceSystemChannelUpdate,
		DeleteContext: resourceSystemChannelDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Description: "Manage the system channel of a Discord server.",
		Schema: map[string]*schema.Schema{
			"server_id": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The ID of the server to manage the system channel for.",
			},
			"system_channel_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The ID of the channel that will be used as the system channel.",
			},
			"system_channel_flags": {
				Type:     schema.TypeInt,
				Optional: true,
				Computed: true,
				Description: "System channel flags. Bitwise OR of: " +
					"suppress member join notifications (`1`), " +
					"suppress premium subscriptions (`2`), " +
					"suppress server setup tips (`4`), " +
					"suppress join notification sticker replies (`8`).",
				ValidateFunc: validation.IntBetween(0, 15),
			},
			"id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The ID of the server.",
			},
		},
	}
}

// The system channel is written as raw JSON: discordgo's GuildParams drops a
// zero system_channel_flags and an empty system_channel_id (omitempty), so
// neither "no suppressed messages" nor "no system channel" could be sent.
func editSystemChannel(ctx context.Context, m interface{}, serverId string, params map[string]interface{}) diag.Diagnostics {
	client := m.(*Context).Session
	endpoint := discordgo.EndpointGuild(serverId)
	if _, err := client.RequestWithBucketID("PATCH", endpoint, params, endpoint, discordgo.WithContext(ctx)); err != nil {
		return diag.Errorf("Failed to edit server %s: %s", serverId, err.Error())
	}
	return nil
}

func resourceSystemChannelCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	serverId := d.Get("server_id").(string)

	params := map[string]interface{}{"system_channel_id": d.Get("system_channel_id").(string)}
	if flags, ok := configuredInt(d, "system_channel_flags"); ok {
		params["system_channel_flags"] = flags
	}
	if diags := editSystemChannel(ctx, m, serverId, params); diags.HasError() {
		return diags
	}

	d.SetId(serverId)
	return resourceSystemChannelRead(ctx, d, m)
}

func resourceSystemChannelRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Context).Session

	serverId := d.Id()
	server, err := client.Guild(serverId, discordgo.WithContext(ctx))
	if err != nil {
		return diag.Errorf("Error fetching server: %s", err.Error())
	}

	d.Set("server_id", serverId)
	d.Set("system_channel_id", server.SystemChannelID)
	d.Set("system_channel_flags", int(server.SystemChannelFlags))

	return nil
}

func resourceSystemChannelUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	params := map[string]interface{}{}
	if d.HasChange("system_channel_id") {
		params["system_channel_id"] = d.Get("system_channel_id").(string)
	}
	if flags, ok := configuredInt(d, "system_channel_flags"); ok && d.HasChange("system_channel_flags") {
		params["system_channel_flags"] = flags
	}
	if len(params) > 0 {
		if diags := editSystemChannel(ctx, m, d.Id(), params); diags.HasError() {
			return diags
		}
	}
	return resourceSystemChannelRead(ctx, d, m)
}

func resourceSystemChannelDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return editSystemChannel(ctx, m, d.Get("server_id").(string), map[string]interface{}{"system_channel_id": nil})
}
