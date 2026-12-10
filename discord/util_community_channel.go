package discord

import (
	"encoding/json"
	"slices"

	"github.com/bwmarrin/discordgo"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"golang.org/x/net/context"
)

// communityChannelSetting describes one of the channel settings that only a
// Community-enabled server has, such as the rules channel or the community
// updates channel.
//
// The setting is read and written as raw JSON rather than through discordgo's
// Guild and GuildParams, because discordgo has no field for some of them
// (safety_alerts_channel_id).
type communityChannelSetting struct {
	// resourceType is the Terraform resource type, used in log messages.
	resourceType string
	// attribute is the schema attribute holding the channel ID. It is also the
	// field's name in Discord's guild object.
	attribute string
	// label is a human-readable name of the setting, used in messages.
	label string
	// description is the resource description shown in the docs.
	description string
	// clearable says whether Discord lets the setting be unset. The rules and
	// community updates channels must stay set on a Community server; the
	// safety alerts channel may be null.
	clearable bool
}

// communityGuild is the part of a guild object the Community channel settings
// need: the features, and every field by name.
type communityGuild struct {
	ID       string
	Features []string
	Fields   map[string]json.RawMessage
}

func fetchCommunityGuild(ctx context.Context, client *discordgo.Session, serverId string) (communityGuild, error) {
	endpoint := discordgo.EndpointGuild(serverId)
	body, err := client.RequestWithBucketID("GET", endpoint, nil, endpoint, discordgo.WithContext(ctx))
	if err != nil {
		return communityGuild{}, err
	}
	var g communityGuild
	if err := json.Unmarshal(body, &g.Fields); err != nil {
		return communityGuild{}, err
	}
	json.Unmarshal(g.Fields["id"], &g.ID)
	json.Unmarshal(g.Fields["features"], &g.Features)
	return g, nil
}

// channelID reads a channel field, which is null when the setting is unset.
func (g communityGuild) channelID(field string) string {
	var id string
	json.Unmarshal(g.Fields[field], &id)
	return id
}

func resourceDiscordCommunityChannel(s communityChannelSetting) *schema.Resource {
	return &schema.Resource{
		CreateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			serverId := d.Get("server_id").(string)
			if diags := setCommunityChannel(ctx, m, s, serverId, d.Get(s.attribute).(string)); diags.HasError() {
				return diags
			}
			d.SetId(serverId)
			return communityChannelRead(ctx, d, m, s)
		},
		ReadContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			return communityChannelRead(ctx, d, m, s)
		},
		UpdateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			if d.HasChange(s.attribute) {
				if diags := setCommunityChannel(ctx, m, s, d.Id(), d.Get(s.attribute).(string)); diags.HasError() {
					return diags
				}
			}
			return communityChannelRead(ctx, d, m, s)
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			if s.clearable {
				client := m.(*Context).Session
				endpoint := discordgo.EndpointGuild(d.Id())
				params := map[string]interface{}{s.attribute: nil}
				if _, err := client.RequestWithBucketID("PATCH", endpoint, params, endpoint, discordgo.WithContext(ctx)); err != nil {
					return diag.Errorf("Failed to unset the %s of server %s: %s", s.label, d.Id(), err.Error())
				}
				return nil
			}
			// A Community server must keep this channel set, so it cannot be unset.
			// Removing the resource only stops Terraform from managing the setting.
			tflog.Warn(ctx, s.resourceType+": a Community server's "+s.label+" cannot be unset; "+
				"leaving it in place and removing it only from Terraform state.")
			return nil
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Description: s.description,
		Schema: map[string]*schema.Schema{
			"server_id": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The ID of the server to set the " + s.label + " for.",
			},
			s.attribute: {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The ID of the channel to use as the " + s.label + ".",
			},
			"id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The ID of the server.",
			},
		},
	}
}

// setCommunityChannel sets one Community channel setting with Modify Guild.
func setCommunityChannel(ctx context.Context, m interface{}, s communityChannelSetting, serverId, channelId string) diag.Diagnostics {
	client := m.(*Context).Session

	server, err := fetchCommunityGuild(ctx, client, serverId)
	if err != nil {
		return diag.Errorf("Failed to fetch server %s: %s", serverId, err.Error())
	}
	if !slices.Contains(server.Features, string(discordgo.GuildFeatureCommunity)) {
		return diag.Errorf("Server %s does not have the Community feature enabled; "+
			"only a Community server has a %s.", serverId, s.label)
	}

	// Discord honors the Community channel settings only when the COMMUNITY
	// feature is part of the same request. The features field replaces the
	// server's whole set of mutable features, so send the current set back
	// unchanged rather than only COMMUNITY: a shorter list would switch other
	// features off, such as paused invites.
	params := map[string]interface{}{
		"features":  server.Features,
		s.attribute: channelId,
	}
	endpoint := discordgo.EndpointGuild(serverId)
	if _, err := client.RequestWithBucketID("PATCH", endpoint, params, endpoint, discordgo.WithContext(ctx)); err != nil {
		return diag.Errorf("Failed to set the %s of server %s: %s", s.label, serverId, err.Error())
	}

	return nil
}

func communityChannelRead(ctx context.Context, d *schema.ResourceData, m interface{}, s communityChannelSetting) diag.Diagnostics {
	client := m.(*Context).Session

	server, err := fetchCommunityGuild(ctx, client, d.Id())
	if err != nil {
		return diag.Errorf("Failed to fetch server %s: %s", d.Id(), err.Error())
	}

	d.Set("server_id", server.ID)
	d.Set(s.attribute, server.channelID(s.attribute))

	return nil
}
