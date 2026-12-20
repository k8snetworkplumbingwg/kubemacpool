# Kubemacpool

Kubemacpool provides collision-aware MAC address allocation for VirtualMachines in a Kubernetes cluster operating
with multiple CNI plugins, using [Network Plumbing Working Group de-facto standard](https://github.com/k8snetworkplumbingwg/multi-net-spec).

## Deployment

See the deployment guide to learn how to install Kubemacpool on your [arbitrary cluster](doc/deployment-on-arbitrary-cluster.md).

In case you just want to try it out, consider spinning up a [local virtualized cluster](doc/deployment-on-local-cluster.md).

**Note:** For VirtualMachines, Kubemacpool supports primary interface MAC address allocation for [masquerade](https://kubevirt.io/user-guide/virtual_machines/interfaces_and_networks/#masquerade) binding mechanism.

## Usage

Once Kubemacpool is deployed, you can simply create a VirtualMachine, and Kubemacpool will assign a
MAC address unique within its allocation pool. This does not guarantee uniqueness
against Pod MACs; see the [collision detection limitations](doc/vm-creation-example.md).

Pod MAC allocation and allocation-pool tracking are no longer supported.
Post-creation MAC collision detection and alerts remain available for Pods and
VirtualMachineInstances.

For example, a simple VirtualMachine can be created by issuing the following commands:

```bash
wget https://raw.githubusercontent.com/k8snetworkplumbingwg/kubemacpool/master/doc/simple-vm.yaml
kubectl apply -f simple-vm.yaml
```

After VirtualMachine is created, you can check the MAC address under interfaces section:
```bash
kubectl get vm simplevm -oyaml
```

```yaml
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: simplevm
...
spec:
  template:
    spec:
      domain:
        devices:
          interfaces:
          - macAddress: "02:00:00:00:00:00"
            masquerade: {}
            name: default
      networks:
      - name: default
        pod: {}
...
```

For more examples see [VirtualMachine Allocation Example Guide](doc/vm-creation-example.md) and [Pod MAC Collision Detection Guide](doc/pod-creation-example.md).

### Kubemacpool Opt-modes

A user can specify whether MAC addresses will be allocated to VirtualMachines by default or not.
For more information, see [Kubemacpool Opt-Modes](doc/opt-modes.md).

### Collision detection

Collision detection is configured independently of MAC allocation.
For more information, see [Collision detection](doc/collision-detection.md).

### Certificate handling

Part of the Kubemacpool functionality is implemented as a [kubernetes mutating admission webhook](https://kubernetes.io/docs/reference/access-authn-authz/admission-controllers/#mutatingadmissionwebhook) 
to ensure that the MAC address is assigned before VirtualMachine is created.
This webhook uses self signed certificate. For more information see [certificate handling](doc/certificate-handling.md).

### Metrics
Kubemacpool [Prometheus](https://prometheus.io/) exposes the following metrics (see `doc/metrics.md`):
- `kmp_mac_collisions`
- `kubevirt_kmp_duplicate_macs`

`kubevirt_kmp_duplicate_macs` is deprecated. Use `kmp_mac_collisions` instead.

The metric can be used as a data source for firing alert using [Alertmanager](https://prometheus.io/docs/alerting/latest/alertmanager/).

**Prometheus integration:** To integrate with Prometheus Operator, apply `kubemacpool-monitoring.yaml` (it includes `ServiceMonitor`/`PrometheusRule` and related resources). Apply it only when those CRDs are available.


#### Metrics endpoint deployment
Kubemacpool Deployment consists of the `manager` container, which exposes a metrics endpoint on port `8443`.
* The port is controlled by the `manager` app `--metric-addr` flag.
