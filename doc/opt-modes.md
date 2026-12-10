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

## Collision detection namespace modes

Collision detection for Pods and VirtualMachineInstances (VMIs) is configured
independently of MAC allocation. The manager accepts:

- `--pod-collision-opt-mode=opt-in|opt-out`
- `--vmi-collision-opt-mode=opt-in|opt-out`

Both binary defaults are `opt-out`. The release manifests explicitly use Pod
`opt-in` and VMI `opt-out`; test manifests explicitly use `opt-out` for both.
Configure these independently in `config/release/collision_modes_patch.yaml`
or `config/test/collision_modes_patch.yaml`, then regenerate the corresponding
manifest. Changing a global mode rolls the manager Deployment. These JSON
patches append only the collision flags, leaving other arguments unchanged.

Namespace selection uses collision-only labels:

- `kubemacpool.io/pod-collision-detection=enabled|disabled`
- `kubemacpool.io/vmi-collision-detection=enabled|disabled`

In `opt-in` mode, only namespaces with the corresponding `enabled` label are
included. In `opt-out` mode, namespaces are included unless the corresponding
label is `disabled`. Namespaces labeled `runlevel=0|1` or
`openshift.io/run-level=0|1` are always excluded from collision detection.
Namespace label changes are read without a manager rollout when resources are
next reconciled; changing a label does not itself trigger an immediate rescan.
Both reconciled objects and collision candidates follow their own resource
type's selection, including Pod/VMI collisions in the same namespace.

For example, enable Pod collision detection in an opt-in namespace without
changing MAC allocation:

```bash
kubectl label namespace example-namespace kubemacpool.io/pod-collision-detection=enabled
```

Allocation webhook modes and custom namespace selectors no longer configure
collision detection. When upgrading, namespaces using the old
`mutatepods.kubemacpool.io` or `mutatevirtualmachines.kubemacpool.io` labels must
also receive the appropriate collision-only labels to preserve their collision
selection intent (`allocate` becomes `enabled`, `ignore` becomes `disabled`).
Retain allocation labels where MAC allocation behavior should remain unchanged.
Custom webhook selectors must be translated into explicit collision labels.
VM allocation and Pod allocation, reservations, and startup initialization are
unchanged; direct VMIs are monitored by the VMI collision controller.
