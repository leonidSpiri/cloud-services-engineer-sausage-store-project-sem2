package terratest

import (
	"context"
	"slices"
	"testing"
	"time"

	compute "github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	vpc "github.com/yandex-cloud/go-genproto/yandex/cloud/vpc/v1"
	vpcsdk "github.com/yandex-cloud/go-sdk/services/vpc/v1"
)

func TestProdSecurityGroup(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	outputs := terraformOutputs(t, ctx,
		"vm_prod_id", "prod_security_group_id", "prod_security_group_name",
	)
	cloud := cloudSDK(t, ctx)
	instance := getInstance(t, ctx, cloud, outputs["vm_prod_id"])

	groupID := outputs["prod_security_group_id"]
	if !slices.ContainsFunc(instance.GetNetworkInterfaces(), func(nic *compute.NetworkInterface) bool {
		return slices.Contains(nic.GetSecurityGroupIds(), groupID)
	}) {
		t.Fatalf("Security group %q is not attached to %s", groupID, instance.GetName())
	}

	group, err := vpcsdk.NewSecurityGroupClient(cloud).Get(ctx, &vpc.GetSecurityGroupRequest{SecurityGroupId: groupID})
	if err != nil {
		t.Fatalf("Get security group %q: %v", groupID, err)
	}
	if name, expected := group.GetName(), outputs["prod_security_group_name"]; name != expected {
		t.Errorf("Security group %q is named %q, want %q", groupID, name, expected)
	}
}
