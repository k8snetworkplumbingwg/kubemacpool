# Collision detection

Collision detection for Pods and VirtualMachineInstances (VMIs) is configured
independently of MAC allocation. Both detectors are enabled by default in the
binary. The manager accepts two boolean flags to disable them:

- `--disable-pod-collision-detection`
- `--disable-vm-collision-detection`

The release manifest sets `--disable-pod-collision-detection`, leaving VMI
collision detection enabled and Pod collision detection disabled, matching which
allocation webhooks manage resources by default in a release deployment. The
default and test manifests omit both flags, enabling both detectors. Configure
the flags in the manager Deployment's container arguments. Changing a flag rolls
the manager Deployment.

Each flag applies cluster-wide to that resource type. Disabling Pod detection
excludes Pods from VMI collision reports too; disabling VMI detection excludes
VMIs from Pod collision reports. Mixed Pod/VMI collisions require both detectors
to be enabled. KubeVirt-owned Pods remain excluded because their MACs are tracked
through VMIs.

These flags do not change MAC allocation behavior.
