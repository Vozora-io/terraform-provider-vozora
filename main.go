// The Vozora Terraform provider. It is a client of the Vozora API (https://www.vozora.io/docs/api):
// every resource is one or two of that API's endpoints.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/Vozora-io/terraform-provider-vozora/internal/provider"
)

var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "run with support for debuggers")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/vozora-io/vozora",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
