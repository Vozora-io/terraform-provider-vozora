package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- vozora_dns_zone

type dnsZone struct{ has }
type dnsZoneModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Nameservers types.List   `tfsdk:"nameservers"`
}
type apiZone struct {
	ID, Name    string
	Verified    bool
	Nameservers []string
	Records     []struct {
		Name, Type string
		TTL        int64
		Values     []string
	}
}

func (r *dnsZone) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_dns_zone"
}

func (r *dnsZone) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A domain hosted on Vozora DNS. It answers once the domain's registrar points it at the nameservers. DNS hosting is free.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "A domain you control, such as example.com, in lowercase."},
			"nameservers": schema.ListAttribute{
				ElementType: types.StringType, Computed: true, PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				Description: "The nameservers to give the domain's registrar.",
			},
		},
	}
}

func (r *dnsZone) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m dnsZoneModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiZone
	if fail(&resp.Diagnostics, "add the domain", r.c.do(ctx, "POST", "/dns/zones", map[string]string{"name": m.Name.ValueString()}, &out)) {
		return
	}
	m.ID = types.StringValue(out.ID)
	m.Nameservers, _ = types.ListValueFrom(ctx, types.StringType, out.Nameservers)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *dnsZone) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m dnsZoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiZone
	err := r.c.do(ctx, "GET", "/dns/zones/"+seg(m.ID.ValueString()), nil, &out)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the domain", err) {
		return
	}
	m.Name = types.StringValue(out.Name)
	m.Nameservers, _ = types.ListValueFrom(ctx, types.StringType, out.Nameservers)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *dnsZone) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *dnsZone) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m dnsZoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/dns/zones/"+seg(m.ID.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the domain", err)
	}
}

func (r *dnsZone) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ---- vozora_dns_record: every value of one name and type

type dnsRecord struct{ has }
type dnsRecordModel struct {
	ID     types.String `tfsdk:"id"`
	ZoneID types.String `tfsdk:"zone_id"`
	Name   types.String `tfsdk:"name"`
	Type   types.String `tfsdk:"type"`
	TTL    types.Int64  `tfsdk:"ttl"`
	Values types.Set    `tfsdk:"values"`
}

func (r *dnsRecord) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_dns_record"
}

func (r *dnsRecord) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "All the values of one name and type in a domain, such as the two MX servers of example.com. Write values as the API returns them, or every plan will show a change: host names in CNAME, NS, MX and SRV values end with a dot (\"10 mail.example.net.\"), and IPv6 addresses are lowercase.",
		Attributes: map[string]schema.Attribute{
			"id":      schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"zone_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"name":    schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The name within the domain, such as www, or @ for the domain itself. Lowercase."},
			"type":    schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "A, AAAA, CNAME, MX, TXT, SRV or NS."},
			"ttl":     schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(3600), Description: "Seconds, 60 to 86400."},
			"values":  schema.SetAttribute{ElementType: types.StringType, Required: true},
		},
	}
}

func (r *dnsRecord) put(ctx context.Context, m *dnsRecordModel) error {
	var values []string
	m.Values.ElementsAs(ctx, &values, false)
	return r.c.do(ctx, "PUT", "/dns/zones/"+seg(m.ZoneID.ValueString())+"/records/"+seg(m.Type.ValueString())+"/"+seg(m.Name.ValueString()), map[string]any{"ttl": m.TTL.ValueInt64(), "values": values}, nil)
}

func (r *dnsRecord) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if fail(&resp.Diagnostics, "set the DNS record", r.put(ctx, &m)) {
		return
	}
	m.ID = types.StringValue(m.ZoneID.ValueString() + "/" + m.Type.ValueString() + "/" + m.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *dnsRecord) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiZone
	err := r.c.do(ctx, "GET", "/dns/zones/"+seg(m.ZoneID.ValueString()), nil, &out)
	if err != nil && !notFound(err) {
		fail(&resp.Diagnostics, "read the domain", err)
		return
	}
	for _, rec := range out.Records {
		if rec.Name == m.Name.ValueString() && strings.EqualFold(rec.Type, m.Type.ValueString()) {
			m.TTL = types.Int64Value(rec.TTL)
			m.Values, _ = types.SetValueFrom(ctx, types.StringType, rec.Values)
			resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *dnsRecord) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if fail(&resp.Diagnostics, "set the DNS record", r.put(ctx, &m)) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *dnsRecord) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	err := r.c.do(ctx, "DELETE", "/dns/zones/"+seg(m.ZoneID.ValueString())+"/records/"+seg(m.Type.ValueString())+"/"+seg(m.Name.ValueString()), nil, nil)
	if !notFound(err) {
		fail(&resp.Diagnostics, "delete the DNS record", err)
	}
}

// ---- vozora_bucket

type bucket struct{ has }
type bucketModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	LimitGB    types.Int64  `tfsdk:"limit_gb"`
	Versioning types.Bool   `tfsdk:"versioning"`
	Public     types.Bool   `tfsdk:"public"`
	URL        types.String `tfsdk:"url"`
}
type apiBucket struct {
	ID, Name, URL string
	LimitGB       int64 `json:"limit_gb"`
	Versioning    bool
	Public        bool
}

func (r *bucket) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "vozora_bucket"
}

func (r *bucket) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An object storage (S3) bucket. Destroying it deletes every object in it. The S3 key for all of the account's buckets is the vozora_storage_key data source.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name":       schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "3 to 63 lowercase letters, digits and hyphens. Bucket names are shared by every customer, like domain names."},
			"limit_gb":   schema.Int64Attribute{Required: true, Description: "The most the bucket may hold, 1 to 1024."},
			"versioning": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Keep earlier versions of objects that are overwritten or deleted."},
			"public":     schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Let anyone with the address read and list every object, without a key."},
			"url":        schema.StringAttribute{Computed: true, PlanModifiers: keep},
		},
	}
}

func (r *bucket) fill(m *bucketModel, b apiBucket) {
	m.ID, m.Name, m.URL = types.StringValue(b.ID), types.StringValue(b.Name), types.StringValue(b.URL)
	m.LimitGB, m.Versioning, m.Public = types.Int64Value(b.LimitGB), types.BoolValue(b.Versioning), types.BoolValue(b.Public)
}

func (r *bucket) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m bucketModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiBucket
	if fail(&resp.Diagnostics, "create the bucket", r.c.do(ctx, "POST", "/buckets", map[string]any{"name": m.Name.ValueString(), "limit_gb": m.LimitGB.ValueInt64(), "versioning": m.Versioning.ValueBool()}, &out)) {
		return
	}
	m.ID = types.StringValue(out.ID)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), m.ID)...)
	if m.Public.ValueBool() && fail(&resp.Diagnostics, "make the bucket public", r.c.do(ctx, "PATCH", "/buckets/"+seg(out.ID), map[string]bool{"public": true}, &out)) {
		return
	}
	r.fill(&m, out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *bucket) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m bucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiBucket
	err := r.c.do(ctx, "GET", "/buckets/"+seg(m.ID.ValueString()), nil, &out)
	if notFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if fail(&resp.Diagnostics, "read the bucket", err) {
		return
	}
	r.fill(&m, out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *bucket) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m bucketModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &m.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var out apiBucket
	in := map[string]any{"limit_gb": m.LimitGB.ValueInt64(), "versioning": m.Versioning.ValueBool(), "public": m.Public.ValueBool()}
	if fail(&resp.Diagnostics, "change the bucket", r.c.do(ctx, "PATCH", "/buckets/"+seg(m.ID.ValueString()), in, &out)) {
		return
	}
	r.fill(&m, out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *bucket) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m bucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if err := r.c.do(ctx, "DELETE", "/buckets/"+seg(m.ID.ValueString()), nil, nil); !notFound(err) {
		fail(&resp.Diagnostics, "delete the bucket", err)
	}
}

func (r *bucket) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
