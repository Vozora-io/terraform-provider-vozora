package provider

import (
	"context"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- vozora_network

type network struct{ has }
type networkModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	CIDR types.String `tfsdk:"cidr"`
}
type apiNetwork struct {
	ID, Name string
	CIDR     *string
	Servers  []struct {
		ID string
		IP *string
	}
}

func (r *network) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_network"
}

func (r *network) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A private network, with its own address range, for servers to reach each other on. Charged monthly from credit.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Lowercase letters, digits and hyphens, starting with a letter. Unique in the account."},
			"cidr": schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "The range servers on the network get their addresses from."},
		},
	}
}

func (r *network) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m networkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiNetwork
	if fail(&resp.Diagnostics, "create the network", r.c.do(ctx, "POST", "/networks", map[string]string{"name": m.Name.ValueString()}, &out)) {
		return
	}
	m.ID, m.CIDR = types.StringValue(out.ID), types.StringPointerValue(out.CIDR)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *network) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m networkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiNetwork
	err := r.c.do(ctx, "GET", "/networks/"+seg(m.ID.ValueString()), nil, &out)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the network", err) {
		return
	}
	m.Name, m.CIDR = types.StringValue(out.Name), types.StringPointerValue(out.CIDR)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *network) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *network) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m networkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/networks/"+seg(m.ID.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the network", err)
	}
}

func (r *network) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ---- vozora_network_attachment

type networkAttachment struct{ has }
type networkAttachmentModel struct {
	ID        types.String `tfsdk:"id"`
	NetworkID types.String `tfsdk:"network_id"`
	ServerID  types.String `tfsdk:"server_id"`
	IP        types.String `tfsdk:"ip"`
}

func (r *networkAttachment) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_network_attachment"
}

func (r *networkAttachment) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Puts a server on a private network. The server takes an address there by DHCP. A network's first server can take a minute.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"network_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"server_id":  schema.StringAttribute{Required: true, PlanModifiers: replace},
			"ip":         schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "The server's address on the network."},
		},
	}
}

func memberIP(n apiNetwork, server string) (*string, bool) {
	for _, s := range n.Servers {
		if s.ID == server {
			return s.IP, true
		}
	}
	return nil, false
}

func (r *networkAttachment) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m networkAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiNetwork
	if fail(&resp.Diagnostics, "put the server on the network", r.c.do(ctx, "PUT", "/networks/"+seg(m.NetworkID.ValueString())+"/servers/"+seg(m.ServerID.ValueString()), map[string]string{}, &out)) {
		return
	}
	ip, _ := memberIP(out, m.ServerID.ValueString())
	m.ID = types.StringValue(m.NetworkID.ValueString() + "/" + m.ServerID.ValueString())
	m.IP = types.StringPointerValue(ip)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *networkAttachment) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m networkAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiNetwork
	err := r.c.do(ctx, "GET", "/networks/"+seg(m.NetworkID.ValueString()), nil, &out)
	if err != nil && !notFound(err) {
		fail(&resp.Diagnostics, "read the network", err)
		return
	}
	ip, on := memberIP(out, m.ServerID.ValueString())
	if !on {
		resp.State.RemoveResource(ctx)
		return
	}
	m.IP = types.StringPointerValue(ip)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *networkAttachment) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *networkAttachment) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m networkAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	err := r.c.do(ctx, "DELETE", "/networks/"+seg(m.NetworkID.ValueString())+"/servers/"+seg(m.ServerID.ValueString()), nil, nil)
	// Already off the network (the server was deleted first, say) is what was wanted
	if err != nil && !notFound(err) && !strings.Contains(err.Error(), "not on this network") {
		fail(&resp.Diagnostics, "take the server off the network", err)
	}
}

// ---- vozora_volume

type volume struct{ has }
type volumeModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	SizeGB     types.Int64  `tfsdk:"size_gb"`
	SnapshotID types.String `tfsdk:"snapshot_id"`
	ServerID   types.String `tfsdk:"server_id"`
}
type apiVolume struct {
	ID, Name, State string
	SizeGB          int64   `json:"size_gb"`
	ServerID        *string `json:"server_id"`
}

func (r *volume) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_volume"
}

func (r *volume) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A volume: an extra disk that can be moved between servers. Charged per GB from credit. Give either size_gb, for an empty volume, or snapshot_id, for one holding a snapshot's contents; with snapshot_id, server_id restores it onto that server.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Lowercase letters, digits and hyphens, starting with a letter. Unique in the account."},
			"size_gb": schema.Int64Attribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIfConfigured(), int64planmodifier.UseStateForUnknown()},
				Description: "1 to 500. A volume cannot be resized: changing this replaces it, and its contents are lost.",
			},
			"snapshot_id": schema.StringAttribute{Optional: true, PlanModifiers: replace},
			"server_id": schema.StringAttribute{
				Optional: true, PlanModifiers: replace,
				Description: "With snapshot_id: the server to restore the snapshot onto. The volume is made attached to it, where that server can use it; on local storage a volume that holds data stays on the host it is made on. Do not also declare a vozora_volume_attachment for this volume. Changing it replaces the volume.",
			},
		},
	}
}

func (r *volume) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m volumeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := map[string]any{"name": m.Name.ValueString()}
	if !m.SizeGB.IsNull() && !m.SizeGB.IsUnknown() {
		in["size_gb"] = m.SizeGB.ValueInt64()
	}
	if !m.SnapshotID.IsNull() {
		in["snapshot_id"] = m.SnapshotID.ValueString()
	}
	if !m.ServerID.IsNull() {
		if m.SnapshotID.IsNull() {
			resp.Diagnostics.AddError("server_id needs snapshot_id", "server_id restores a snapshot onto a server. To attach an empty volume, use vozora_volume_attachment.")
			return
		}
		in["server_id"] = m.ServerID.ValueString()
	}
	var out apiVolume
	if fail(&resp.Diagnostics, "create the volume", r.c.do(ctx, "POST", "/volumes", in, &out)) {
		return
	}
	m.ID, m.SizeGB = types.StringValue(out.ID), types.Int64Value(out.SizeGB)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *volume) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m volumeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiVolume
	err := r.c.do(ctx, "GET", "/volumes/"+seg(m.ID.ValueString()), nil, &out)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the volume", err) {
		return
	}
	m.Name, m.SizeGB = types.StringValue(out.Name), types.Int64Value(out.SizeGB)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *volume) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *volume) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m volumeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A volume made attached (server_id) is detached first: the API refuses to delete an attached volume,
	// and refuses to detach one that is not attached, so look first.
	if !m.ServerID.IsNull() {
		var out apiVolume
		err := r.c.do(ctx, "GET", "/volumes/"+seg(m.ID.ValueString()), nil, &out)
		if notFound(err) {
			return
		}
		if fail(&resp.Diagnostics, "read the volume before deleting it", err) {
			return
		}
		if out.ServerID != nil && fail(&resp.Diagnostics, "detach the volume before deleting it", r.c.do(ctx, "DELETE", "/volumes/"+seg(m.ID.ValueString())+"/server", nil, nil)) {
			return
		}
	}
	if err := r.c.do(ctx, "DELETE", "/volumes/"+seg(m.ID.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the volume", err)
	}
}

func (r *volume) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ---- vozora_volume_attachment

type volumeAttachment struct{ has }
type volumeAttachmentModel struct {
	ID       types.String `tfsdk:"id"`
	VolumeID types.String `tfsdk:"volume_id"`
	ServerID types.String `tfsdk:"server_id"`
}

func (r *volumeAttachment) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_volume_attachment"
}

func (r *volumeAttachment) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches a volume to a server, where it appears as a new disk to format and mount. Unmount it inside the server before destroying this.",
		Attributes: map[string]schema.Attribute{
			"id":        schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"volume_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"server_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
		},
	}
}

func (r *volumeAttachment) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m volumeAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if fail(&resp.Diagnostics, "attach the volume", r.c.do(ctx, "PUT", "/volumes/"+seg(m.VolumeID.ValueString())+"/server", map[string]string{"server_id": m.ServerID.ValueString()}, nil)) {
		return
	}
	m.ID = types.StringValue(m.VolumeID.ValueString() + "/" + m.ServerID.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *volumeAttachment) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m volumeAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiVolume
	err := r.c.do(ctx, "GET", "/volumes/"+seg(m.VolumeID.ValueString()), nil, &out)
	if err != nil && !notFound(err) {
		fail(&resp.Diagnostics, "read the volume", err)
		return
	}
	if out.ServerID == nil || *out.ServerID != m.ServerID.ValueString() {
		resp.State.RemoveResource(ctx)
	}
}

func (r *volumeAttachment) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *volumeAttachment) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m volumeAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	id := m.VolumeID.ValueString()
	err := r.c.do(ctx, "DELETE", "/volumes/"+seg(id)+"/server", nil, nil)
	if err != nil && !notFound(err) && !strings.Contains(err.Error(), "is not attached") {
		fail(&resp.Diagnostics, "detach the volume", err)
		return
	}
	// The volume can be deleted only once the platform has let go of it
	fail(&resp.Diagnostics, "detach the volume", poll(ctx, 5*time.Minute, "the volume to be detached", func() (bool, error) {
		var out apiVolume
		err := r.c.do(ctx, "GET", "/volumes/"+seg(id), nil, &out)
		return notFound(err) || (err == nil && out.ServerID == nil), ignore404(err)
	}))
}

func ignore404(err error) error {
	if notFound(err) {
		return nil
	}
	return err
}
