package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var replace = []planmodifier.String{stringplanmodifier.RequiresReplace()}
var keep = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}

// ---- vozora_ssh_key

type sshKey struct{ has }
type sshKeyModel struct {
	Name        types.String `tfsdk:"name"`
	PublicKey   types.String `tfsdk:"public_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

func (r *sshKey) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_ssh_key"
}

func (r *sshKey) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A saved SSH public key, to put on new servers. Deleting it does not remove it from servers already created with it.",
		Attributes: map[string]schema.Attribute{
			"name":        schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Lowercase letters, digits and hyphens."},
			"public_key":  schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The contents of a .pub file."},
			"fingerprint": schema.StringAttribute{Computed: true, PlanModifiers: keep},
		},
	}
}

func (r *sshKey) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out struct{ Name, Fingerprint string }
	if fail(&resp.Diagnostics, "save the SSH key", r.c.do(ctx, "POST", "/ssh-keys", map[string]string{"name": m.Name.ValueString(), "public_key": m.PublicKey.ValueString()}, &out)) {
		return
	}
	m.Fingerprint = types.StringValue(out.Fingerprint)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *sshKey) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out struct{ Name, Fingerprint string }
	err := r.c.do(ctx, "GET", "/ssh-keys/"+seg(m.Name.ValueString()), nil, &out)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the SSH key", err) {
		return
	}
	m.Fingerprint = types.StringValue(out.Fingerprint)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *sshKey) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {} // every attribute replaces

func (r *sshKey) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/ssh-keys/"+seg(m.Name.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the SSH key", err)
	}
}

// ---- vozora_firewall

type firewall struct{ has }
type firewallModel struct {
	Name types.String `tfsdk:"name"`
}

func (r *firewall) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_firewall"
}

func (r *firewall) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A firewall: a named set of rules for inbound traffic, which servers are put in. It blocks whatever no rule allows; outbound traffic is open. Every account already has one called \"default\", which this resource does not manage.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Up to 32 lowercase letters, digits and hyphens, starting with a letter."},
		},
	}
}

func (r *firewall) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m firewallModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if fail(&resp.Diagnostics, "create the firewall", r.c.do(ctx, "POST", "/firewalls", map[string]string{"name": m.Name.ValueString()}, nil)) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *firewall) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m firewallModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.c.do(ctx, "GET", "/firewalls/"+seg(m.Name.ValueString()), nil, nil)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	fail(&resp.Diagnostics, "read the firewall", err)
}

func (r *firewall) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *firewall) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m firewallModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/firewalls/"+seg(m.Name.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the firewall", err)
	}
}

func (r *firewall) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

// ---- vozora_firewall_rule

type firewallRule struct{ has }
type firewallRuleModel struct {
	ID       types.String `tfsdk:"id"`
	Firewall types.String `tfsdk:"firewall"`
	Protocol types.String `tfsdk:"protocol"`
	Ports    types.String `tfsdk:"ports"`
	CIDR     types.String `tfsdk:"cidr"`
}
type apiRule struct{ ID, Protocol, Ports, CIDR string }
type apiFirewall struct {
	Name  string
	Rules []apiRule
}

func (r *firewallRule) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_firewall_rule"
}

func (r *firewallRule) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "One rule allowing inbound traffic through a firewall. It takes effect at once on every server in the firewall. An IPv4 range does not cover IPv6: add a second rule for ::/0.",
		Attributes: map[string]schema.Attribute{
			"id":       schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"firewall": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The firewall's name. Use \"default\" for the account's default firewall."},
			"protocol": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "tcp, udp, icmp (ping) or all."},
			"ports":    schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: "For tcp and udp: one port (\"443\") or a range (\"8000-8100\")."},
			"cidr":     schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The source range, such as 0.0.0.0/0, ::/0 or 203.0.113.7/32. Lowercase."},
		},
	}
}

func (r *firewallRule) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m firewallRuleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := map[string]string{"protocol": m.Protocol.ValueString(), "cidr": m.CIDR.ValueString()}
	if !m.Ports.IsNull() {
		in["ports"] = m.Ports.ValueString()
	}
	var out apiRule
	if fail(&resp.Diagnostics, "add the firewall rule", r.c.do(ctx, "POST", "/firewalls/"+seg(m.Firewall.ValueString())+"/rules", in, &out)) {
		return
	}
	m.ID = types.StringValue(out.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *firewallRule) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m firewallRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var fw apiFirewall
	err := r.c.do(ctx, "GET", "/firewalls/"+seg(m.Firewall.ValueString()), nil, &fw)
	if err != nil && !notFound(err) {
		fail(&resp.Diagnostics, "read the firewall", err)
		return
	}
	for _, rule := range fw.Rules {
		if rule.ID == m.ID.ValueString() {
			return // a rule cannot be changed in place, so what is in state is what it is
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *firewallRule) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *firewallRule) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m firewallRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/firewalls/"+seg(m.Firewall.ValueString())+"/rules/"+seg(m.ID.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "remove the firewall rule", err)
	}
}
