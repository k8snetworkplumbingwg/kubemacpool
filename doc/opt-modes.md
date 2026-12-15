# Kubemacpool Opt-Modes

Kubemacpool supports Opt-In and Opt-Out opt-modes, in order to control whether MAC address will 
be allocated to all VirtualMachines and Pods by default or not.
- Opt-Out mode means that MAC addresses for VirtualMachines/Pods are allocated by default, unless specifically chosen by adding a namespace label to exclude it.
- Opt-In mode means that MAC addresses for VirtualMachines/Pods are not allocated by default, unless specifically chosen by adding a namespace label to include it.

The opt-mode can be set for Pods and VirtualMachines separately.

**Note:** The default opt-mode for [testing manifests](../config/test/kubemacpool.yaml) is opt-out for VirtualMachines and Pods. 

**Note:** The default allocation opt-mode for [release manifests](../config/release/kubemacpool.yaml) is opt-out for VirtualMachines and opt-in for Pods.

To set Kubemacpool to allocate all VirtualMachines and Pods by default (For more information on  [opt-out Mode](#How-to-opt-out-kubemacpool-MAC-assignment-for-a-namespace-in-Opt-out-mode)):
```bash
cp config/default/mutatepods_opt_out_patch.yaml config/test/mutatepods_opt_mode_patch.yaml
cp config/default/mutatevirtualmachines_opt_out_patch.yaml config/test/mutatevirtualmachines_opt_mode_patch.yaml
make generate-test
```

To set kubemacpool to not allocate all VirtualMachines and Pods by default (see [opt-in Mode](#How-to-opt-in-kubemacpool-MAC-assignment-for-a-namespace-in-Opt-in-mode))):
```bash
cp config/default/mutatepods_opt_in_patch.yaml config/test/mutatepods_opt_mode_patch.yaml
cp config/default/mutatevirtualmachines_opt_in_patch.yaml config/test/mutatevirtualmachines_opt_mode_patch.yaml
make generate-test
```

**Note:** The User can of course set Pods and VirtualMachines to separate opt-modes by sub-setting the above snippets. 

## Opt-out namespace when in Opt-out mode

You can opt-out MAC address assignment on your namespace by adding the following labels:
- `mutatepods.kubemacpool.io=ignore` - to opt-out MAC assignment for Pods in your namespace
- `mutatevirtualmachines.kubemacpool.io=ignore` - to opt-out MAC assignment for VMs in your namespace

To disable Kubemacpool MAC address assignment on a specific namespace:
```bash
kubectl label namespace example-namespace mutatepods.kubemacpool.io=ignore mutatevirtualmachines.kubemacpool.io=ignore
namespace/example-namespace labeled
```

To re-enable Kubemacpool MAC address assignment in a namespace:
```bash
kubectl label namespace example-namespace mutatepods.kubemacpool.io- mutatevirtualmachines.kubemacpool.io-
namespace/example-namespace labeled
```

## Opt-in namespace when in Opt-in mode

You can opt-in Kubemacpool MAC address assignment on your namespace by adding the following labels:
- `mutatepods.kubemacpool.io=allocate` - to opt-in MAC assignment for Pods in your namespace
- `mutatevirtualmachines.kubemacpool.io=allocate` - to opt-in MAC assignment for VMs in your namespace

To disable Kubemacpool MAC address assignment on a specific namespace:
```bash
kubectl label namespace example-namespace mutatepods.kubemacpool.io- mutatevirtualmachines.kubemacpool.io-
namespace/example-namespace labeled
```

To re-enable Kubemacpool MAC address assignment in a namespace:
```bash
kubectl label namespace example-namespace mutatepods.kubemacpool.io=allocate mutatevirtualmachines.kubemacpool.io=allocate
namespace/example-namespace labeled
```

## Collision detection

Collision detection for Pods and VirtualMachineInstances (VMIs) is configured
independently of MAC allocation. The manager accepts two flags with values
`enable` or `disable`, shown here with their defaults:

- `--pod-collision-detection=disable`
- `--vmi-collision-detection=enable`

These are the binary and release manifest defaults: VMI collision detection is
enabled and Pod collision detection is disabled, matching which allocation
webhooks manage resources by default in a release deployment. The test manifest
explicitly enables both. Configure the flags in
`config/default/manager/manager.yaml` (or an overlay), then regenerate the
manifests. Changing a flag rolls the manager Deployment.

Each flag applies cluster-wide to that resource type, both when reconciling it
and when finding collision candidates. Disabling Pod detection excludes Pods
from VMI collision reports too; disabling VMI detection excludes VMIs from Pod
collision reports. Mixed Pod/VMI collisions require both flags to be enabled.
KubeVirt-owned Pods remain excluded because their MACs are tracked through VMIs.

Collision detection does not use namespace selectors, allocation labels, or
the `runlevel` and `openshift.io/run-level` exclusions. The allocation webhooks
retain their existing namespace selection and critical-namespace exclusions.

Before this change, collision detection followed the allocation webhook's
namespace selection. On upgrade, review the flags: enabled detection now covers
all namespaces, including those excluded from allocation. Namespace-specific
collision opt-in/opt-out is no longer supported. Retain allocation labels where
MAC allocation behavior should remain unchanged.
VM allocation and Pod allocation, reservations, and startup initialization are
unchanged; direct VMIs are monitored by the VMI collision controller.
