package terratest

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gruntwork-io/terratest/modules/terraform/v2"
	compute "github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/services/compute/v1"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
)

func TestVirtualMachineAvailability(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	outputs := terraformOutputs(t, ctx,
		"vm_dev_id", "vm_dev_name", "vm_dev_address",
		"vm_prod_id", "vm_prod_name", "vm_prod_address",
	)
	cloud := cloudSDK(t, ctx)

	for _, vm := range []struct{ env, name string }{
		{env: "dev", name: "vm-dev"},
		{env: "prod", name: "vm-prod"},
	} {
		t.Run(vm.name, func(t *testing.T) {
			prefix := "vm_" + vm.env
			if name := outputs[prefix+"_name"]; name != vm.name {
				t.Fatalf("Terraform output %s_name = %q, want %q", prefix, name, vm.name)
			}
			address := outputs[prefix+"_address"]
			if _, err := netip.ParseAddr(address); err != nil {
				t.Fatalf("Terraform output %s_address is invalid: %v", prefix, err)
			}

			apiCtx, cancelAPI := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancelAPI()
			instance := getInstance(t, apiCtx, cloud, outputs[prefix+"_id"])
			if name := instance.GetName(); name != vm.name {
				t.Fatalf("Compute instance %q is named %q, want %q", instance.GetId(), name, vm.name)
			}
			if !slices.ContainsFunc(instance.GetNetworkInterfaces(), func(nic *compute.NetworkInterface) bool {
				return nic.GetPrimaryV4Address().GetOneToOneNat().GetAddress() == address
			}) {
				t.Fatalf("Compute instance %q does not have public IP %s", vm.name, address)
			}
			if err := waitForSSH(t.Context(), address); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func terraformOutputs(t *testing.T, ctx context.Context, keys ...string) map[string]string {
	t.Helper()

	options := &terraform.Options{
		TerraformDir:    "..",
		TerraformBinary: "terraform",
	}
	values, err := terraform.OutputForKeysContextE(t, ctx, options, keys)
	if err != nil {
		t.Fatalf("Read Terraform outputs: %v", err)
	}
	outputs := make(map[string]string, len(keys))
	for _, key := range keys {
		value, ok := values[key].(string)
		if !ok || value == "" {
			t.Fatalf("Terraform output %q must be a non-empty string", key)
		}
		outputs[key] = value
	}
	return outputs
}

func cloudSDK(t *testing.T, ctx context.Context) *ycsdk.SDK {
	t.Helper()

	keyFile := os.Getenv("YC_SERVICE_ACCOUNT_KEY_FILE")
	if keyFile == "" {
		t.Fatal("Set YC_SERVICE_ACCOUNT_KEY_FILE to the authorized key file")
	}
	creds, err := credentials.ServiceAccountKeyFile(keyFile)
	if err != nil {
		t.Fatalf("Read Yandex Cloud authorized key: %v", err)
	}
	cloud, err := ycsdk.Build(ctx, options.WithCredentials(creds))
	if err != nil {
		t.Fatalf("Initialize Yandex Cloud SDK: %v", err)
	}
	return cloud
}

func getInstance(t *testing.T, ctx context.Context, cloud *ycsdk.SDK, id string) *compute.Instance {
	t.Helper()

	instance, err := computesdk.NewInstanceClient(cloud).Get(ctx, &compute.GetInstanceRequest{InstanceId: id})
	if err != nil {
		t.Fatalf("Get compute instance %q: %v", id, err)
	}
	return instance
}

func waitForSSH(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	target := net.JoinHostPort(address, "22")
	dialer := net.Dialer{Timeout: 5 * time.Second}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		conn, err := dialer.DialContext(ctx, "tcp", target)
		if err == nil {
			conn.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for TCP %s: %w", target, err)
		case <-ticker.C:
		}
	}
}
