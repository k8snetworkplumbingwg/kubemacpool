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
	"net"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/k8snetworkplumbingwg/kubemacpool/pkg/names"
)

var _ = Describe("Collision namespace selection", func() {
	const (
		collisionEnabled   = "enabled"
		collisionDisabled  = "disabled"
		allocationIgnore   = "ignore"
		allocationAllocate = "allocate"
	)
	for _, resource := range []struct {
		name, label, otherLabel, webhook string
		option                           func(OptMode) poolManagerOption
		check                            func(*PoolManager, string) (bool, error)
		checkAllocation                  func(*PoolManager, string) (bool, error)
	}{
		{"Pod", names.POD_COLLISION_NAMESPACE_LABEL, names.VMI_COLLISION_NAMESPACE_LABEL, podsWebhookName,
			WithPodCollisionOptMode, (*PoolManager).IsPodManagedForCollisionDetection, (*PoolManager).IsPodManaged},
		{"VMI", names.VMI_COLLISION_NAMESPACE_LABEL, names.POD_COLLISION_NAMESPACE_LABEL, virtualMachnesWebhookName,
			WithVMICollisionOptMode, (*PoolManager).IsVMIManagedForCollisionDetection, (*PoolManager).IsVirtualMachineManaged},
	} {
		Context(resource.name, func() {
			var ns *corev1.Namespace
			var kubeClient client.Client

			newManager := func(opts ...poolManagerOption) *PoolManager {
				start, err := net.ParseMAC("02:00:00:00:00:00")
				Expect(err).NotTo(HaveOccurred())
				end, err := net.ParseMAC("02:00:00:00:00:ff")
				Expect(err).NotTo(HaveOccurred())
				p, err := NewPoolManager(kubeClient, kubeClient, start, end, testManagerNamespace, false, 10, opts...)
				Expect(err).NotTo(HaveOccurred())
				return p
			}

			BeforeEach(func() {
				ns = &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "collision-test", Labels: map[string]string{}}}
				kubeClient = fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(ns).Build()
			})

			DescribeTable("selects only by its collision mode and label", func(mode OptMode, value string, expected bool) {
				if value != "" {
					ns.Labels[resource.label] = value
				}
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				var opts []poolManagerOption
				if mode != "" {
					opts = append(opts, resource.option(mode))
				}
				managed, err := resource.check(newManager(opts...), ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(Equal(expected))
			},
				Entry("defaults to opt-out for missing labels", OptMode(""), "", true),
				Entry("defaults to opt-out for disabled labels", OptMode(""), collisionDisabled, false),
				Entry("opt-in includes enabled", OptInMode, collisionEnabled, true),
				Entry("opt-in excludes disabled", OptInMode, collisionDisabled, false),
				Entry("opt-in excludes missing", OptInMode, "", false),
				Entry("opt-in excludes old allocation values", OptInMode, allocationAllocate, false),
				Entry("opt-out includes enabled", OptOutMode, collisionEnabled, true),
				Entry("opt-out excludes disabled", OptOutMode, collisionDisabled, false),
				Entry("opt-out includes missing", OptOutMode, "", true),
				Entry("opt-out does not interpret old allocation values", OptOutMode, allocationIgnore, true),
			)

			DescribeTable("always excludes critical namespaces", func(key, value string) {
				ns.Labels[key] = value
				ns.Labels[resource.label] = collisionEnabled
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				for _, mode := range []OptMode{OptInMode, OptOutMode} {
					managed, err := resource.check(newManager(resource.option(mode)), ns.Name)
					Expect(err).NotTo(HaveOccurred())
					Expect(managed).To(BeFalse())
				}
			},
				Entry("Kubernetes runlevel 0", names.K8S_RUNLABEL, "0"),
				Entry("Kubernetes runlevel 1", names.K8S_RUNLABEL, "1"),
				Entry("OpenShift runlevel 0", names.OPENSHIFT_RUNLABEL, "0"),
				Entry("OpenShift runlevel 1", names.OPENSHIFT_RUNLABEL, "1"),
			)

			It("does not exclude noncritical runlevels", func() {
				ns.Labels[names.K8S_RUNLABEL] = "2"
				ns.Labels[names.OPENSHIFT_RUNLABEL] = "2"
				ns.Labels[resource.label] = collisionEnabled
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				managed, err := resource.check(newManager(resource.option(OptInMode)), ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(BeTrue())
			})

			It("reads changed collision labels without rebuilding the manager", func() {
				p := newManager()
				for _, value := range []string{collisionDisabled, collisionEnabled} {
					ns.Labels[resource.label] = value
					Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
					managed, err := resource.check(p, ns.Name)
					Expect(err).NotTo(HaveOccurred())
					Expect(managed).To(Equal(value == collisionEnabled))
				}
			})

			It("ignores the other resource's labels and mode", func() {
				ns.Labels[resource.otherLabel] = collisionEnabled
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				// The other mode stays opt-out while this resource opts in.
				managed, err := resource.check(newManager(resource.option(OptInMode)), ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(BeFalse())
				ns.Labels[resource.otherLabel] = collisionDisabled
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				managed, err = resource.check(newManager(), ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(BeTrue())
			})

			It("returns namespace lookup errors", func() {
				managed, err := resource.check(newManager(), "missing")
				Expect(err).To(HaveOccurred())
				Expect(managed).To(BeFalse())

				lookupErr := fmt.Errorf("namespace lookup unavailable")
				kubeClient = fake.NewClientBuilder().WithScheme(scheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
					Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
						return lookupErr
					},
				}).Build()
				managed, err = resource.check(newManager(), ns.Name)
				Expect(err).To(MatchError(ContainSubstring(lookupErr.Error())))
				Expect(managed).To(BeFalse())
			})

			DescribeTable("does not depend on allocation webhook configuration", func(selector *metav1.LabelSelector) {
				ns.Labels[resource.label] = collisionEnabled
				ns.Labels[resource.webhook] = allocationIgnore
				Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
				webhooks := &admissionv1.MutatingWebhookConfiguration{
					ObjectMeta: metav1.ObjectMeta{Name: mutatingWebhookConfigName},
					Webhooks:   []admissionv1.MutatingWebhook{{Name: resource.webhook, NamespaceSelector: selector}},
				}
				Expect(kubeClient.Create(context.Background(), webhooks)).To(Succeed())
				p := newManager(resource.option(OptInMode))
				managed, err := resource.check(p, ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(BeTrue())
				Expect(kubeClient.Delete(context.Background(), webhooks)).To(Succeed())
				managed, err = resource.check(p, ns.Name)
				Expect(err).NotTo(HaveOccurred())
				Expect(managed).To(BeTrue())
			},
				Entry("nil selector", (*metav1.LabelSelector)(nil)),
				Entry("custom selector", &metav1.LabelSelector{MatchLabels: map[string]string{"custom": "namespace"}}),
				Entry("malformed selector", &metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
					{Key: "custom", Operator: "invalid"},
				}}),
			)

			It("keeps allocation and collision namespace decisions independent", func() {
				webhooks := &admissionv1.MutatingWebhookConfiguration{
					ObjectMeta: metav1.ObjectMeta{Name: mutatingWebhookConfigName},
					Webhooks: []admissionv1.MutatingWebhook{{
						Name: resource.webhook,
						NamespaceSelector: &metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
							{Key: resource.webhook, Operator: metav1.LabelSelectorOpNotIn, Values: []string{allocationIgnore}},
						}},
					}},
				}
				Expect(kubeClient.Create(context.Background(), webhooks)).To(Succeed())
				p := newManager()
				for _, collisionSelected := range []bool{true, false} {
					if collisionSelected {
						ns.Labels[resource.label] = collisionEnabled
						ns.Labels[resource.webhook] = allocationIgnore
					} else {
						ns.Labels[resource.label] = collisionDisabled
						ns.Labels[resource.webhook] = allocationAllocate
					}
					Expect(kubeClient.Update(context.Background(), ns)).To(Succeed())
					collision, err := resource.check(p, ns.Name)
					Expect(err).NotTo(HaveOccurred())
					allocation, err := resource.checkAllocation(p, ns.Name)
					Expect(err).NotTo(HaveOccurred())
					Expect(collision).To(Equal(collisionSelected))
					Expect(allocation).To(Equal(!collisionSelected))
				}
			})
		})
	}
})
