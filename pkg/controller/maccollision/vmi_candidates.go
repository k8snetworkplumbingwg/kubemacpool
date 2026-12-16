/*
Copyright 2025 The KubeMacPool Authors.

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

package maccollision

import (
	"context"

	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"
	kubevirtv1 "kubevirt.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func listVMIsByMAC(ctx context.Context, k8sClient client.Client, normalizedMAC string) (*kubevirtv1.VirtualMachineInstanceList, error) {
	vmiList := &kubevirtv1.VirtualMachineInstanceList{}
	if err := k8sClient.List(ctx, vmiList, client.MatchingFields{MacAddressIndexName: normalizedMAC}); err != nil {
		return nil, errors.Wrap(err, "failed to list VMIs by MAC")
	}
	return vmiList, nil
}

func listRunningVMIsByMAC(ctx context.Context, k8sClient client.Client, normalizedMAC string) ([]*kubevirtv1.VirtualMachineInstance, error) {
	vmiList, err := listVMIsByMAC(ctx, k8sClient, normalizedMAC)
	if err != nil {
		return nil, err
	}

	var runningVMIs []*kubevirtv1.VirtualMachineInstance
	for i := range vmiList.Items {
		vmi := &vmiList.Items[i]
		if vmi.Status.Phase != kubevirtv1.Running {
			continue
		}
		runningVMIs = append(runningVMIs, vmi)
	}

	return runningVMIs, nil
}

func listRunningVMIsByMACWithExcludeUID(ctx context.Context, k8sClient client.Client, normalizedMAC string, excludeUID types.UID) ([]*kubevirtv1.VirtualMachineInstance, error) {
	vmiList, err := listVMIsByMAC(ctx, k8sClient, normalizedMAC)
	if err != nil {
		return nil, err
	}

	var filtered []*kubevirtv1.VirtualMachineInstance
	for i := range vmiList.Items {
		vmi := &vmiList.Items[i]
		if vmi.Status.Phase != kubevirtv1.Running {
			continue
		}
		if vmi.UID == excludeUID {
			continue
		}
		filtered = append(filtered, vmi)
	}

	return filtered, nil
}
