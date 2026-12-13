package main

import (
	"context"
	"flag"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/plugin"
)

type providerServer struct {
	tfprotov5.ProviderServer
}

func (s providerServer) PrepareProviderConfig(ctx context.Context, req *tfprotov5.PrepareProviderConfigRequest) (*tfprotov5.PrepareProviderConfigResponse, error) {
	resp, err := s.ProviderServer.PrepareProviderConfig(ctx, req)
	if err != nil || resp == nil {
		return resp, err
	}
	// Terraform includes the source line for attribute diagnostics, even for
	// sensitive arguments. Keep the warning without quoting a literal PAT.
	pat := tftypes.NewAttributePath().WithAttributeName("personal_access_token")
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Severity == tfprotov5.DiagnosticSeverityWarning && pat.Equal(diagnostic.Attribute) {
			diagnostic.Attribute = nil
			diagnostic.Summary = "Provider argument personal_access_token is deprecated"
		}
	}
	return resp, nil
}

func main() {
	var debug bool

	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	plugin.Serve(&plugin.ServeOpts{
		Debug:        debug,
		ProviderAddr: "registry.terraform.io/pakalucki/azuredevops",
		GRPCProviderFunc: func() tfprotov5.ProviderServer {
			return providerServer{azuredevops.Provider().GRPCProvider()}
		},
	})
}
