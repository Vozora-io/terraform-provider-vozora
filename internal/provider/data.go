package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- data.vozora_plans

type plansData struct{ hasData }

var planType = map[string]attr.Type{"name": types.StringType, "label": types.StringType, "vcpus": types.Int64Type, "memory_mb": types.Int64Type, "disk_gb": types.Int64Type, "hourly_price": types.Float64Type}

func (d *plansData) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "vozora_plans"
}

func (d *plansData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The server sizes on sale, cheapest first, with their hourly price in pounds.",
		Attributes: map[string]schema.Attribute{
			"plans": schema.ListAttribute{Computed: true, ElementType: types.ObjectType{AttrTypes: planType}},
		},
	}
}

func (d *plansData) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var out struct {
		Items []struct {
			Name, Label string
			VCPUs       int64   `json:"vcpus"`
			MemoryMB    int64   `json:"memory_mb"`
			DiskGB      *int64  `json:"disk_gb"`
			HourlyPrice float64 `json:"hourly_price"`
		}
	}
	if err := d.c.do(ctx, "GET", "/plans", nil, &out); err != nil {
		resp.Diagnostics.AddError("Could not list sizes", err.Error())
		return
	}
	items := out.Items
	for i := range items { // cheapest first; there are a handful
		for j := i + 1; j < len(items); j++ {
			if items[j].HourlyPrice < items[i].HourlyPrice {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	plans := make([]attr.Value, 0, len(items))
	for _, p := range items {
		plans = append(plans, types.ObjectValueMust(planType, map[string]attr.Value{
			"name": types.StringValue(p.Name), "label": types.StringValue(p.Label), "vcpus": types.Int64Value(p.VCPUs), "memory_mb": types.Int64Value(p.MemoryMB),
			"disk_gb": types.Int64PointerValue(p.DiskGB), "hourly_price": types.Float64Value(p.HourlyPrice),
		}))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, struct {
		Plans types.List `tfsdk:"plans"`
	}{types.ListValueMust(types.ObjectType{AttrTypes: planType}, plans)})...)
}

// ---- data.vozora_images

type imagesData struct{ hasData }

var imageType = map[string]attr.Type{"name": types.StringType, "label": types.StringType}

func (d *imagesData) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "vozora_images"
}

func (d *imagesData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The operating system images a server can be created from.",
		Attributes: map[string]schema.Attribute{
			"images": schema.ListAttribute{Computed: true, ElementType: types.ObjectType{AttrTypes: imageType}},
		},
	}
}

func (d *imagesData) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var out struct {
		Items []struct{ Name, Label string }
	}
	if err := d.c.do(ctx, "GET", "/images", nil, &out); err != nil {
		resp.Diagnostics.AddError("Could not list images", err.Error())
		return
	}
	images := make([]attr.Value, 0, len(out.Items))
	for _, i := range out.Items {
		images = append(images, types.ObjectValueMust(imageType, map[string]attr.Value{"name": types.StringValue(i.Name), "label": types.StringValue(i.Label)}))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, struct {
		Images types.List `tfsdk:"images"`
	}{types.ListValueMust(types.ObjectType{AttrTypes: imageType}, images)})...)
}

// ---- data.vozora_storage_key

type storageKeyData struct{ hasData }

func (d *storageKeyData) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "vozora_storage_key"
}

func (d *storageKeyData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The S3 endpoint and access key for all of the account's buckets. The key is made with the account's first bucket, so read this after a vozora_bucket (depends_on). Needs the storage_keys:read permission. The secret is stored in Terraform's state.",
		Attributes: map[string]schema.Attribute{
			"endpoint":   schema.StringAttribute{Computed: true},
			"access_key": schema.StringAttribute{Computed: true},
			"secret_key": schema.StringAttribute{Computed: true, Sensitive: true},
		},
	}
}

func (d *storageKeyData) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var out struct {
		Endpoint  string
		AccessKey string `json:"access_key"`
		SecretKey string `json:"secret_key"`
	}
	if err := d.c.do(ctx, "GET", "/storage/key", nil, &out); err != nil {
		resp.Diagnostics.AddError("Could not read the S3 key", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, struct {
		Endpoint  types.String `tfsdk:"endpoint"`
		AccessKey types.String `tfsdk:"access_key"`
		SecretKey types.String `tfsdk:"secret_key"`
	}{types.StringValue(out.Endpoint), types.StringValue(out.AccessKey), types.StringValue(out.SecretKey)})...)
}
