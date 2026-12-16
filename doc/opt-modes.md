# Kubemacpool Opt-Modes

Kubemacpool supports Opt-In and Opt-Out opt-modes, in order to control whether MAC addresses
are allocated to VirtualMachines by default.
- Opt-Out mode means that MAC addresses for VirtualMachines are allocated by default, unless specifically chosen by adding a namespace label to exclude it.
- Opt-In mode means that MAC addresses for VirtualMachines are not allocated by default, unless specifically chosen by adding a namespace label to include it.

KubeMacPool no longer allocates or reserves MAC addresses for Pods. Pod and VMI
collision detection is configured independently as described below.

**Note:** The default allocation opt-mode for both [testing manifests](../config/test/kubemacpool.yaml) and [release manifests](../config/release/kubemacpool.yaml) is opt-out for VirtualMachines.

To enable VM allocation by default:
```bash
cp config/default/mutatevirtualmachines_opt_out_patch.yaml config/test/mutatevirtualmachines_opt_mode_patch.yaml
make generate-test
```

To disable VM allocation by default:
```bash
cp config/default/mutatevirtualmachines_opt_in_patch.yaml config/test/mutatevirtualmachines_opt_mode_patch.yaml
make generate-test
```

## Opt-out namespace when in Opt-out mode

You can opt-out VM allocation on your namespace by adding the following label:
- `mutatevirtualmachines.kubemacpool.io=ignore` - to opt-out MAC assignment for VMs in your namespace

To disable VM allocation on a specific namespace:
```bash
kubectl label namespace example-namespace mutatevirtualmachines.kubemacpool.io=ignore
namespace/example-namespace labeled
```

To re-enable VM allocation in a namespace:
```bash
kubectl label namespace example-namespace mutatevirtualmachines.kubemacpool.io-
namespace/example-namespace labeled
```

## Opt-in namespace when in Opt-in mode

You can opt-in VM allocation on your namespace by adding the following label:
- `mutatevirtualmachines.kubemacpool.io=allocate` - to opt-in MAC assignment for VMs in your namespace

To disable VM allocation on a specific namespace:
```bash
kubectl label namespace example-namespace mutatevirtualmachines.kubemacpool.io-
namespace/example-namespace labeled
```

To re-enable VM allocation in a namespace:
```bash
kubectl label namespace example-namespace mutatevirtualmachines.kubemacpool.io=allocate
namespace/example-namespace labeled
```

## Collision detection

Collision detection for Pods and VirtualMachineInstances (VMIs) is configured
independently of MAC allocation. The manager accepts two flags with values
`enable` or `disable`, shown here with their defaults:

- `--pod-collision-detection=disable`
- `--vmi-collision-detection=enable`

These are the binary and release manifest defaults: VMI collision detection is
enabled and Pod collision detection is disabled. The test manifest
explicitly enables both. Configure the flags in
`config/default/manager/manager.yaml` (or an overlay), then regenerate the
manifests. Changing a flag rolls the manager Deployment.

Each flag applies cluster-wide to that resource type, both when reconciling it
and when finding collision candidates. Disabling Pod detection excludes Pods
from VMI collision reports too; disabling VMI detection excludes VMIs from Pod
collision reports. Mixed Pod/VMI collisions require both flags to be enabled.
KubeVirt-owned Pods remain excluded because their MACs are tracked through VMIs.

Collision detection does not use namespace selectors, allocation labels, or
the `runlevel` and `openshift.io/run-level` exclusions. The VM allocation webhook
retains its existing namespace selection and critical-namespace exclusions.

Before this change, collision detection followed the allocation webhook's
namespace selection. On upgrade, review the flags: enabled detection now covers
all namespaces, including those excluded from allocation. Namespace-specific
collision opt-in/opt-out is no longer supported. Retain allocation labels where
MAC allocation behavior should remain unchanged.
VM allocation is unchanged. KubeMacPool no longer tracks Pod MACs in its
allocation pool.

**Note:** If a VMI is created directly and not through a VM, it does not receive
MAC allocation from Kubemacpool. It remains subject to post-creation collision
detection when VMI collision detection is enabled.
