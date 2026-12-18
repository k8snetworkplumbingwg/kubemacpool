/*
Copyright 2019 The KubeMacPool authors.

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

package controller

import (
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/controller/maccollision"
	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/pool-manager"
)

// AddToManagerFuncs is a list of functions to add all Controllers to the Manager
var AddToManagerFuncs []func(manager.Manager, *pool_manager.PoolManager) error

// AddToManager adds all Controllers to the Manager
func AddToManager(
	m manager.Manager, poolManager *pool_manager.PoolManager, collisionDetection maccollision.CollisionDetectionConfig,
) error {
	for _, f := range AddToManagerFuncs {
		if err := f(m, poolManager); err != nil {
			return err
		}
	}
	if err := addPodCollisionController(m, poolManager, collisionDetection); err != nil {
		return err
	}
	return addVMICollisionController(m, poolManager, collisionDetection)
}
