/*
Copyright 2026 The KubeMacPool Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package pool_manager

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/names"
)

// IsPodManagedForCollisionDetection selects namespaces independently of MAC allocation.
func (p *PoolManager) IsPodManagedForCollisionDetection(namespace string) (bool, error) {
	return p.isNamespaceManagedForCollisionDetection(namespace, names.POD_COLLISION_NAMESPACE_LABEL, p.podCollisionOptMode)
}

// IsVMIManagedForCollisionDetection selects namespaces independently of VM MAC allocation.
func (p *PoolManager) IsVMIManagedForCollisionDetection(namespace string) (bool, error) {
	return p.isNamespaceManagedForCollisionDetection(namespace, names.VMI_COLLISION_NAMESPACE_LABEL, p.vmiCollisionOptMode)
}

func (p *PoolManager) isNamespaceManagedForCollisionDetection(namespace, label string, mode OptMode) (bool, error) {
	ns := &corev1.Namespace{}
	if err := p.cachedKubeClient.Get(context.Background(), client.ObjectKey{Name: namespace}, ns); err != nil {
		return false, fmt.Errorf("failed to get namespace: %w", err)
	}

	for _, key := range []string{names.K8S_RUNLABEL, names.OPENSHIFT_RUNLABEL} {
		if value := ns.Labels[key]; value == "0" || value == "1" {
			return false, nil
		}
	}

	if mode == OptInMode {
		return ns.Labels[label] == "enabled", nil
	}
	return ns.Labels[label] != "disabled", nil
}
