package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- vozora_server

type server struct{ has }
type serverModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Plan         types.String `tfsdk:"plan"`
	Image        types.String `tfsdk:"image"`
	SSHKey       types.String `tfsdk:"ssh_key"`
	Firewalls    types.Set    `tfsdk:"firewalls"`
	Waive        types.Bool   `tfsdk:"waive_cancellation_right"`
	DailyBackups types.Bool   `tfsdk:"daily_backups"`
	IPv4         types.String `tfsdk:"ipv4"`
	IPv6         types.String `tfsdk:"ipv6"`
	LoginUser    types.String `tfsdk:"login_user"`
	NetLimited   types.Int64  `tfsdk:"network_limited_mbps"`
}
type apiServer struct {
	ID, Name, State, Plan string
	IPv4, IPv6            *string
	Firewalls             []string
	Billing               string
	LoginUser             string `json:"login_user"`
	NetLimited            *int64 `json:"network_limited_mbps"`
}

func (r *server) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_server"
}

func (r *server) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An hourly server, paid from the account's credit. The account needs credit for 24 hours of all its servers. Changing the size or the firewalls stops the server, makes the change and starts it again; changing the name, image or SSH key replaces it.",
		Attributes: map[string]schema.Attribute{
			"id":      schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name":    schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Lowercase letters, digits and hyphens, starting with a letter. Unique in the account."},
			"plan":    schema.StringAttribute{Required: true, Description: "The size's name, such as nano-g2 (see the vozora_plans data source). A server can only move to a larger size."},
			"image":   schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The image's name, such as ubuntu-24.04 (see the vozora_images data source)."},
			"ssh_key": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The name of a vozora_ssh_key."},
			"firewalls": schema.SetAttribute{
				ElementType: types.StringType, Optional: true, Computed: true, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Description: "Names of the firewalls the server is in. Omitted: the account's default firewall.",
			},
			"waive_cancellation_right": schema.BoolAttribute{
				Required:    true,
				Description: "Must be true. The server starts at once, so you give up the 14-day right to cancel it for a refund. You can still destroy it at any time and stop paying.",
			},
			"daily_backups":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Take a backup of the server's disk every day and keep the newest seven. Backups are charged for. A backup of a running server is crash-consistent, like pulling the power cord: stop the server first for a clean copy, or for a database use its own dump. Keep a copy of anything important somewhere else as well."},
			"ipv4":                 schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"ipv6":                 schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"network_limited_mbps": schema.Int64Attribute{Computed: true, Description: "Null unless Vozora has lowered this server's network limit under the Acceptable Use Policy, section 4: then the limit in Mbps each way. Every server is otherwise limited to 200 Mbps each way."},
			"login_user":           schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "The user the server's SSH key logs in as (ubuntu or debian, from the image). Root is through sudo; there is no root password."},
		},
	}
}

func (r *server) get(ctx context.Context, id string) (apiServer, error) {
	var s apiServer
	return s, r.c.do(ctx, "GET", "/servers/"+seg(id), nil, &s)
}

// wait reads the server until it is in the wanted state.
func (r *server) wait(ctx context.Context, id, want string) (apiServer, error) {
	var s apiServer
	err := poll(ctx, 15*time.Minute, fmt.Sprintf("the server to be %s", want), func() (bool, error) {
		var err error
		if s, err = r.get(ctx, id); err != nil {
			return false, err
		}
		if s.State == "error" {
			return false, fmt.Errorf("the platform could not start the server; it is in state \"error\"")
		}
		return s.State == want && (want != "running" || s.IPv4 != nil), nil
	})
	return s, err
}

func (r *server) fill(ctx context.Context, m *serverModel, s apiServer) {
	m.ID = types.StringValue(s.ID)
	m.Name = types.StringValue(s.Name)
	m.Plan = types.StringValue(s.Plan)
	m.IPv4 = types.StringPointerValue(s.IPv4)
	m.IPv6 = types.StringPointerValue(s.IPv6)
	m.LoginUser = types.StringValue(s.LoginUser)
	m.NetLimited = types.Int64PointerValue(s.NetLimited)
	m.Firewalls, _ = types.SetValueFrom(ctx, types.StringType, s.Firewalls)
}

func (r *server) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m serverModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !m.Waive.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("waive_cancellation_right"), "The cancellation right must be waived", "An hourly server starts at once. Set waive_cancellation_right = true to confirm you give up the 14-day right to cancel it for a refund.")
		return
	}
	in := map[string]any{"name": m.Name.ValueString(), "plan": m.Plan.ValueString(), "image": m.Image.ValueString(), "ssh_key": m.SSHKey.ValueString(), "waive_cancellation_right": true}
	if !m.Firewalls.IsNull() && !m.Firewalls.IsUnknown() {
		var names []string
		resp.Diagnostics.Append(m.Firewalls.ElementsAs(ctx, &names, false)...)
		in["firewalls"] = names
	}
	var made apiServer
	if fail(&resp.Diagnostics, "create the server", r.c.do(ctx, "POST", "/servers", in, &made)) {
		return
	}
	// It exists and is charged for from here: record it before waiting, so a failed wait does not lose it
	m.ID = types.StringValue(made.ID)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), m.ID)...)
	s, err := r.wait(ctx, made.ID, "running")
	if fail(&resp.Diagnostics, "start the server", err) {
		return
	}
	if m.DailyBackups.ValueBool() && fail(&resp.Diagnostics, "turn on daily backups", r.c.do(ctx, "PUT", "/servers/"+seg(made.ID)+"/backups/daily", map[string]bool{"enabled": true}, nil)) {
		return
	}
	r.fill(ctx, &m, s)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *server) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m serverModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.get(ctx, m.ID.ValueString())
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the server", err) {
		return
	}
	var backups struct{ Daily bool }
	if fail(&resp.Diagnostics, "read the server's backups", r.c.do(ctx, "GET", "/servers/"+seg(s.ID)+"/backups", nil, &backups)) {
		return
	}
	r.fill(ctx, &m, s)
	m.DailyBackups = types.BoolValue(backups.Daily)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *server) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state serverModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	base := "/servers/" + seg(id)
	resize := !plan.Plan.Equal(state.Plan)
	refirewall := !plan.Firewalls.IsUnknown() && !plan.Firewalls.Equal(state.Firewalls)
	if resize || refirewall {
		// Both need the server stopped. It is started again whether or not the change is accepted.
		cur, err := r.get(ctx, id)
		if fail(&resp.Diagnostics, "read the server", err) {
			return
		}
		if cur.State == "running" {
			if fail(&resp.Diagnostics, "stop the server", r.c.do(ctx, "POST", base+"/power", map[string]string{"action": "stop"}, nil)) {
				return
			}
		}
		if _, err := r.wait(ctx, id, "stopped"); fail(&resp.Diagnostics, "stop the server", err) {
			return
		}
		if resize {
			fail(&resp.Diagnostics, "resize the server", r.c.do(ctx, "POST", base+"/resize", map[string]string{"plan": plan.Plan.ValueString()}, nil))
		}
		if refirewall && !resp.Diagnostics.HasError() {
			var names []string
			resp.Diagnostics.Append(plan.Firewalls.ElementsAs(ctx, &names, false)...)
			fail(&resp.Diagnostics, "change the server's firewalls", r.c.do(ctx, "PUT", base+"/firewalls", map[string][]string{"firewalls": names}, nil))
		}
		if fail(&resp.Diagnostics, "start the server again", r.c.do(ctx, "POST", base+"/power", map[string]string{"action": "start"}, nil)) {
			return
		}
		if _, err := r.wait(ctx, id, "running"); fail(&resp.Diagnostics, "start the server again", err) {
			return
		}
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if !plan.DailyBackups.Equal(state.DailyBackups) && fail(&resp.Diagnostics, "change daily backups", r.c.do(ctx, "PUT", base+"/backups/daily", map[string]bool{"enabled": plan.DailyBackups.ValueBool()}, nil)) {
		return
	}
	s, err := r.get(ctx, id)
	if fail(&resp.Diagnostics, "read the server", err) {
		return
	}
	r.fill(ctx, &plan, s)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *server) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m serverModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	id := m.ID.ValueString()
	if err := r.c.do(ctx, "DELETE", "/servers/"+seg(id), nil, nil); err != nil {
		if !notFound(err) {
			fail(&resp.Diagnostics, "delete the server", err)
		}
		return
	}
	// Gone only when the platform has finished: a firewall or network it was using cannot be deleted before
	err := poll(ctx, 10*time.Minute, "the server to be deleted", func() (bool, error) {
		_, err := r.get(ctx, id)
		if notFound(err) {
			return true, nil
		}
		return false, err
	})
	fail(&resp.Diagnostics, "delete the server", err)
}
