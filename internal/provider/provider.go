package provider

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type vozora struct{ version string }

// New is the provider.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &vozora{version: version} }
}

func (p *vozora) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "vozora"
	resp.Version = p.version
}

func (p *vozora) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage a Vozora account: servers, SSH keys, firewalls, private networks, volumes, DNS and object storage. Resources are paid from the account's prepaid credit; adding credit and monthly servers are done in the console.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Optional: true, Sensitive: true,
				Description: "An API key made in the console under Settings. Prefer the VOZORA_API_KEY environment variable, so the key is never in a file.",
			},
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "Where the Vozora API is. Defaults to VOZORA_ENDPOINT, or https://www.vozora.io.",
			},
		},
	}
}

func (p *vozora) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg struct {
		APIKey   types.String `tfsdk:"api_key"`
		Endpoint types.String `tfsdk:"endpoint"`
	}
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	first := func(values ...string) string {
		for _, v := range values {
			if v != "" {
				return v
			}
		}
		return ""
	}
	key := first(cfg.APIKey.ValueString(), os.Getenv("VOZORA_API_KEY"))
	if key == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "No API key", "Set the VOZORA_API_KEY environment variable to a key made in the Vozora console under Settings.")
		return
	}
	client := &Client{
		endpoint: strings.TrimRight(first(cfg.Endpoint.ValueString(), os.Getenv("VOZORA_ENDPOINT"), "https://www.vozora.io"), "/"),
		key:      key,
		http:     &http.Client{Timeout: 5 * time.Minute}, // some calls wait for the platform: a private network's first server, a volume attach
		agent:    "terraform-provider-vozora/" + p.version,
	}
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *vozora) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &sshKey{} },
		func() resource.Resource { return &firewall{} },
		func() resource.Resource { return &firewallRule{} },
		func() resource.Resource { return &server{} },
		func() resource.Resource { return &network{} },
		func() resource.Resource { return &networkAttachment{} },
		func() resource.Resource { return &volume{} },
		func() resource.Resource { return &volumeAttachment{} },
		func() resource.Resource { return &dnsZone{} },
		func() resource.Resource { return &dnsRecord{} },
		func() resource.Resource { return &bucket{} },
	}
}

func (p *vozora) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &plansData{} },
		func() datasource.DataSource { return &imagesData{} },
		func() datasource.DataSource { return &storageKeyData{} },
	}
}

// has gives every resource and data source the configured client.
type has struct{ c *Client }

func (h *has) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*Client); ok {
		h.c = c
	}
}

type hasData struct{ c *Client }

func (h *hasData) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*Client); ok {
		h.c = c
	}
}

// fail reports an API refusal on a resource. Returns true if there was one.
func fail(diags *diag.Diagnostics, doing string, err error) bool {
	if err == nil {
		return false
	}
	diags.AddError("Could not "+doing, err.Error())
	return true
}
