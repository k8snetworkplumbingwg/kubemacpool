# Kubemacpool Opt-Modes

Kubemacpool supports Opt-In and Opt-Out opt-modes, in order to control whether MAC addresses
are allocated to VirtualMachines by default.
- Opt-Out mode means that MAC addresses for VirtualMachines are allocated by default, unless specifically chosen by adding a namespace label to exclude it.
- Opt-In mode means that MAC addresses for VirtualMachines are not allocated by default, unless specifically chosen by adding a namespace label to include it.

KubeMacPool no longer performs Pod admission MAC allocation or Pod allocation-pool
bookkeeping. Pod and VMI collision detection is configured independently; see
[Collision detection](collision-detection.md).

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

**Note:** If a VMI is created directly and not through a VM, it does not receive
MAC allocation from Kubemacpool. It remains subject to post-creation collision
detection when VMI collision detection is enabled.
