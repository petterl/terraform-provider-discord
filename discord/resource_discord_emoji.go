package discord

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"golang.org/x/net/context"
)

// Discord's limit on an emoji image.
const maxEmojiBytes = 256 * 1024

var emojiImageTypes = map[string]string{
	".png":  "image/png",
	".gif":  "image/gif",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
}

func resourceDiscordEmoji() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceEmojiCreate,
		ReadContext:   resourceEmojiRead,
		UpdateContext: resourceEmojiUpdate,
		DeleteContext: resourceEmojiDelete,
		CustomizeDiff: resourceEmojiCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: resourceEmojiImport,
		},

		Description: "A custom emoji of a server. Discord cannot change an emoji's image, so a new " +
			"image replaces the emoji, and with it its ID: messages that used the old one show its " +
			"name instead. Import an existing emoji with `<server id>:<emoji id>`; the image file is " +
			"then adopted as it is, without replacing the emoji.",
		Schema: map[string]*schema.Schema{
			"server_id": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "ID of the server the emoji belongs to.",
			},
			"name": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringMatch(regexp.MustCompile(`^[A-Za-z0-9_]{2,32}$`),
					"must be 2-32 letters, digits or underscores"),
				Description: "Name of the emoji, used as `:name:`. 2-32 letters, digits or underscores.",
			},
			"file": {
				Type:     schema.TypeString,
				Required: true,
				Description: "Path to the image: PNG, GIF, JPEG or WebP, at most 256 KB. A GIF makes an " +
					"animated emoji. Changing only the path changes nothing; changing the image replaces " +
					"the emoji.",
			},
			"file_sha256": {
				Type:     schema.TypeString,
				Computed: true,
				Description: "SHA-256 of the image the emoji was created from, or adopted with on " +
					"import. A different image under the same path is seen through it.",
			},
			"roles": {
				Type:        schema.TypeSet,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "IDs of the roles allowed to use the emoji. Empty or unset: everyone.",
			},
			"animated": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether the emoji is animated.",
			},
		},
	}
}

// emojiImageChange decides what a planned image hash means for an emoji.
// A new emoji takes the hash. An imported emoji has none in state and adopts
// it, since replacing it would break every message that uses it. An emoji
// created from another image is replaced.
func emojiImageChange(isNew bool, oldHash, newHash string) (set, forceNew bool) {
	switch {
	case isNew, oldHash == "":
		return oldHash != newHash, false
	case oldHash != newHash:
		return true, true
	default:
		return false, false
	}
}

func resourceEmojiCustomizeDiff(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
	if !d.NewValueKnown("file") {
		return nil
	}
	data, err := readEmojiImage(d.Get("file").(string))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	newHash := hex.EncodeToString(sum[:])
	oldHash, _ := d.GetChange("file_sha256")

	set, forceNew := emojiImageChange(d.Id() == "", oldHash.(string), newHash)
	if set {
		if err := d.SetNew("file_sha256", newHash); err != nil {
			return err
		}
	}
	if forceNew {
		return d.ForceNew("file_sha256")
	}
	return nil
}

func readEmojiImage(path string) ([]byte, error) {
	if _, ok := emojiImageTypes[strings.ToLower(filepath.Ext(path))]; !ok {
		return nil, fmt.Errorf("emoji image %s: must be .png, .gif, .jpg, .jpeg or .webp", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read emoji image %s: %w", path, err)
	}
	if len(data) > maxEmojiBytes {
		return nil, fmt.Errorf("emoji image %s is %d bytes; Discord allows at most %d", path, len(data), maxEmojiBytes)
	}
	return data, nil
}

func emojiDataURI(path string, data []byte) string {
	mimeType := emojiImageTypes[strings.ToLower(filepath.Ext(path))]
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func emojiRoles(d *schema.ResourceData) []string {
	roles := []string{}
	for _, r := range d.Get("roles").(*schema.Set).List() {
		roles = append(roles, r.(string))
	}
	return roles
}

func resourceEmojiCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Context).Session
	serverID := d.Get("server_id").(string)
	path := d.Get("file").(string)

	data, err := readEmojiImage(path)
	if err != nil {
		return diag.FromErr(err)
	}
	emoji, err := client.GuildEmojiCreate(serverID, &discordgo.EmojiParams{
		Name:  d.Get("name").(string),
		Image: emojiDataURI(path, data),
		Roles: emojiRoles(d),
	}, discordgo.WithContext(ctx))
	if err != nil {
		return diag.Errorf("Failed to create emoji %s: %s", d.Get("name").(string), err.Error())
	}
	d.SetId(emoji.ID)

	return resourceEmojiRead(ctx, d, m)
}

func resourceEmojiRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Context).Session
	serverID := d.Get("server_id").(string)

	emoji, err := client.GuildEmoji(serverID, d.Id(), discordgo.WithContext(ctx))
	if err != nil {
		if restErr, ok := err.(*discordgo.RESTError); ok && restErr.Response != nil && restErr.Response.StatusCode == http.StatusNotFound {
			d.SetId("")
			return nil
		}
		return diag.Errorf("Failed to read emoji %s: %s", d.Id(), err.Error())
	}

	d.Set("name", emoji.Name)
	d.Set("roles", emoji.Roles)
	d.Set("animated", emoji.Animated)
	return nil
}

func resourceEmojiUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Context).Session
	serverID := d.Get("server_id").(string)

	// file and file_sha256 change here only when an imported emoji adopts its
	// image: Discord holds nothing to update for them.
	if d.HasChanges("name", "roles") {
		// Raw rather than GuildEmojiEdit: its Roles field is omitempty, so an
		// empty list, which opens the emoji to everyone, would not be sent.
		params := emojiEditParams(d)
		endpoint := discordgo.EndpointGuildEmoji(serverID, d.Id())
		if _, err := client.RequestWithBucketID("PATCH", endpoint, params, endpoint, discordgo.WithContext(ctx)); err != nil {
			return diag.Errorf("Failed to update emoji %s: %s", d.Id(), err.Error())
		}
	}

	return resourceEmojiRead(ctx, d, m)
}

// emojiEditParams is the Modify Guild Emoji body. roles is always a list,
// empty when unset, so that removing the roles opens the emoji to everyone.
func emojiEditParams(d *schema.ResourceData) map[string]interface{} {
	return map[string]interface{}{
		"name":  d.Get("name").(string),
		"roles": emojiRoles(d),
	}
}

func resourceEmojiDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Context).Session
	serverID := d.Get("server_id").(string)

	if err := client.GuildEmojiDelete(serverID, d.Id(), discordgo.WithContext(ctx)); err != nil {
		return diag.Errorf("Failed to delete emoji %s: %s", d.Id(), err.Error())
	}
	return nil
}

func resourceEmojiImport(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	serverID, emojiID, err := parseTwoIds(d.Id())
	if err != nil {
		return nil, err
	}
	d.SetId(emojiID)
	d.Set("server_id", serverID)
	return []*schema.ResourceData{d}, nil
}
