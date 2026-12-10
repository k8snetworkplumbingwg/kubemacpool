package maccollision

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	kubevirtv1 "kubevirt.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	pool_manager "github.com/k8snetworkplumbingwg/kubemacpool/pkg/pool-manager"
)

type collisionMapUpdate struct {
	objectRef  pool_manager.ObjectReference
	collisions map[string][]pool_manager.ObjectReference
}

type MockPoolManager struct {
	isVirtualMachineManagedCalls []string
	isPodManagedCalls            []string
	managedNamespaces            map[string]bool
	kubevirtEnabled              bool
	collisionMapUpdates          []collisionMapUpdate
}

func (m *MockPoolManager) IsVMIManagedForCollisionDetection(namespace string) (bool, error) {
	m.isVirtualMachineManagedCalls = append(m.isVirtualMachineManagedCalls, namespace)
	if m.managedNamespaces == nil {
		return true, nil
	}
	return m.managedNamespaces[namespace], nil
}

func (m *MockPoolManager) IsPodManagedForCollisionDetection(namespace string) (bool, error) {
	m.isPodManagedCalls = append(m.isPodManagedCalls, namespace)
	if m.managedNamespaces == nil {
		return true, nil
	}
	return m.managedNamespaces[namespace], nil
}

func (m *MockPoolManager) IsKubevirtEnabled() bool {
	return m.kubevirtEnabled
}

func (m *MockPoolManager) UpdateCollisionsMap(objectRef pool_manager.ObjectReference, collisions map[string][]pool_manager.ObjectReference) {
	m.collisionMapUpdates = append(m.collisionMapUpdates, collisionMapUpdate{
		objectRef:  objectRef,
		collisions: collisions,
	})
}

type MockEventRecorder struct {
	Events []MockEvent
}

type MockEvent struct {
	ObjectNamespace string
	ObjectName      string
	Type            string
	Reason          string
	Message         string
}

func (m *MockEventRecorder) Event(object runtime.Object, eventtype, reason, message string) {
	vmi, ok := object.(*kubevirtv1.VirtualMachineInstance)
	if !ok {
		return
	}
	m.Events = append(m.Events, MockEvent{
		ObjectNamespace: vmi.Namespace,
		ObjectName:      vmi.Name,
		Type:            eventtype,
		Reason:          reason,
		Message:         message,
	})
}

func (m *MockEventRecorder) Eventf(object runtime.Object, eventtype, reason, messageFmt string, args ...interface{}) {
	m.Event(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (m *MockEventRecorder) AnnotatedEventf(object runtime.Object, annotations map[string]string, eventtype, reason, messageFmt string, args ...interface{}) {
	m.Event(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

type vmiOption func(*kubevirtv1.VirtualMachineInstance)

func withPhase(phase kubevirtv1.VirtualMachineInstancePhase) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Status.Phase = phase
	}
}

func withMACs(macs ...string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		for i, mac := range macs {
			name := fmt.Sprintf("net%d", i)
			vmi.Spec.Domain.Devices.Interfaces = append(vmi.Spec.Domain.Devices.Interfaces, kubevirtv1.Interface{
				Name: name,
				InterfaceBindingMethod: kubevirtv1.InterfaceBindingMethod{
					Masquerade: &kubevirtv1.InterfaceMasquerade{},
				},
			})
			vmi.Spec.Networks = append(vmi.Spec.Networks, kubevirtv1.Network{
				Name: name,
				NetworkSource: kubevirtv1.NetworkSource{
					Pod: &kubevirtv1.PodNetwork{},
				},
			})
			vmi.Status.Interfaces = append(vmi.Status.Interfaces,
				kubevirtv1.VirtualMachineInstanceNetworkInterface{
					Name: name,
					MAC:  mac,
				},
			)
		}
	}
}

func withUnsupportedPodNetworkMAC(name, mac string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Spec.Domain.Devices.Interfaces = append(vmi.Spec.Domain.Devices.Interfaces, kubevirtv1.Interface{
			Name: name,
			InterfaceBindingMethod: kubevirtv1.InterfaceBindingMethod{
				Bridge: &kubevirtv1.InterfaceBridge{},
			},
		})
		vmi.Spec.Networks = append(vmi.Spec.Networks, kubevirtv1.Network{
			Name: name,
			NetworkSource: kubevirtv1.NetworkSource{
				Pod: &kubevirtv1.PodNetwork{},
			},
		})
		vmi.Status.Interfaces = append(vmi.Status.Interfaces, kubevirtv1.VirtualMachineInstanceNetworkInterface{
			Name: name,
			MAC:  mac,
		})
	}
}

func withPluginBindingPodNetworkMAC(name, plugin, mac string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Spec.Domain.Devices.Interfaces = append(vmi.Spec.Domain.Devices.Interfaces, kubevirtv1.Interface{
			Name:    name,
			Binding: &kubevirtv1.PluginBinding{Name: plugin},
		})
		vmi.Spec.Networks = append(vmi.Spec.Networks, kubevirtv1.Network{
			Name: name,
			NetworkSource: kubevirtv1.NetworkSource{
				Pod: &kubevirtv1.PodNetwork{},
			},
		})
		vmi.Status.Interfaces = append(vmi.Status.Interfaces, kubevirtv1.VirtualMachineInstanceNetworkInterface{
			Name: name,
			MAC:  mac,
		})
	}
}

func withMultusMAC(name, nadName, mac string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Spec.Domain.Devices.Interfaces = append(vmi.Spec.Domain.Devices.Interfaces, kubevirtv1.Interface{
			Name: name,
			InterfaceBindingMethod: kubevirtv1.InterfaceBindingMethod{
				Bridge: &kubevirtv1.InterfaceBridge{},
			},
		})
		vmi.Spec.Networks = append(vmi.Spec.Networks, kubevirtv1.Network{
			Name: name,
			NetworkSource: kubevirtv1.NetworkSource{
				Multus: &kubevirtv1.MultusNetwork{NetworkName: nadName},
			},
		})
		vmi.Status.Interfaces = append(vmi.Status.Interfaces, kubevirtv1.VirtualMachineInstanceNetworkInterface{
			Name: name,
			MAC:  mac,
		})
	}
}

func withUnnamedStatusMAC(mac string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Status.Interfaces = append(vmi.Status.Interfaces, kubevirtv1.VirtualMachineInstanceNetworkInterface{
			MAC: mac,
		})
	}
}

func withMigrationUIDs(sourceMigrationUID, targetMigrationUID string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		vmi.Status.MigrationState = &kubevirtv1.VirtualMachineInstanceMigrationState{}
		if sourceMigrationUID != "" {
			vmi.Status.MigrationState.SourceState = &kubevirtv1.VirtualMachineInstanceMigrationSourceState{
				VirtualMachineInstanceCommonMigrationState: kubevirtv1.VirtualMachineInstanceCommonMigrationState{
					MigrationUID: types.UID(sourceMigrationUID),
				},
			}
		}
		if targetMigrationUID != "" {
			vmi.Status.MigrationState.TargetState = &kubevirtv1.VirtualMachineInstanceMigrationTargetState{
				VirtualMachineInstanceCommonMigrationState: kubevirtv1.VirtualMachineInstanceCommonMigrationState{
					MigrationUID: types.UID(targetMigrationUID),
				},
			}
		}
	}
}

func withLocalMigrationUID(uid string) vmiOption {
	return func(vmi *kubevirtv1.VirtualMachineInstance) {
		if vmi.Status.MigrationState == nil {
			vmi.Status.MigrationState = &kubevirtv1.VirtualMachineInstanceMigrationState{}
		}
		vmi.Status.MigrationState.MigrationUID = types.UID(uid)
	}
}

func newVMI(namespace, name string, opts ...vmiOption) *kubevirtv1.VirtualMachineInstance {
	vmi := &kubevirtv1.VirtualMachineInstance{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			UID:       types.UID(namespace + "-" + name + "-uid"),
		},
	}

	for _, opt := range opts {
		opt(vmi)
	}

	return vmi
}

func setupReconciler(mockPoolManager *MockPoolManager, objects ...client.Object) (*VMIReconciler, *MockEventRecorder, client.Client) {
	scheme := runtime.NewScheme()
	_ = kubevirtv1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objects...).
		WithIndex(&kubevirtv1.VirtualMachineInstance{}, MacAddressIndexName, IndexVMIByMAC).
		WithIndex(&corev1.Pod{}, PodMacAddressIndexName, IndexPodByMAC).
		Build()

	mockRecorder := &MockEventRecorder{Events: []MockEvent{}}

	reconciler := &VMIReconciler{
		Client:      fakeClient,
		poolManager: mockPoolManager,
		recorder:    mockRecorder,
	}

	return reconciler, mockRecorder, fakeClient
}

var _ = Describe("VMI Collision Controller", func() {
	const (
		testNamespace = "test-ns"
		testVMIName   = "test-vmi"
		testMAC1      = "aa:bb:cc:dd:ee:01"
		testMAC2      = "aa:bb:cc:dd:ee:02"
	)

	var (
		mockPoolManager *MockPoolManager
		mockRecorder    *MockEventRecorder
		reconciler      *VMIReconciler
		ctx             context.Context
	)

	BeforeEach(func() {
		mockPoolManager = &MockPoolManager{
			isVirtualMachineManagedCalls: []string{},
			managedNamespaces:            nil,
		}
		ctx = context.Background()
	})

	Describe("Reconcile", func() {
		Context("when VMI is not found", func() {
			It("should clean up collision tracking", func() {
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "non-existent-vmi",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI is in non-managed namespace", func() {
			It("should skip collision detection without cleanup", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				mockPoolManager.managedNamespaces = map[string]bool{testNamespace: false}
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      testVMIName,
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockPoolManager.isVirtualMachineManagedCalls).To(ContainElement(testNamespace))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI is not running", func() {
			It("should clean up collision tracking for Pending phase", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Pending),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      testVMIName,
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should clean up collision tracking for Succeeded phase", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Succeeded),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      testVMIName,
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI has no MAC addresses", func() {
			It("should not report any collisions", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      testVMIName,
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI is running with no collisions", func() {
			It("should report no collisions", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      testVMIName,
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI has MAC collision with another running VMI", func() {
			It("should report collision", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				// Verify events were emitted on both VMIs
				Expect(mockRecorder.Events).To(HaveLen(2))

				// Expected message (sorted VMI list for deduplication)
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))

				Expect(mockRecorder.Events[0].Message).To(Equal(mockRecorder.Events[1].Message))
			})

			It("should report collision across namespaces", func() {
				vmi1 := newVMI("ns1", "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI("ns2", "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: "ns1",
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				// Verify events were emitted on both VMIs across namespaces
				Expect(mockRecorder.Events).To(HaveLen(2))

				// Expected message (sorted by namespace/name)
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, "ns1", "vmi1", "ns2", "vmi2")

				// Check event on vmi1
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: "ns1",
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))

				// Check event on vmi2
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: "ns2",
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should report multiple collisions for same MAC", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi3 := newVMI(testNamespace, "vmi3",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2, vmi3)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(3))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2", testNamespace, "vmi3")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi3",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should handle VMI with multiple MACs having different collision states", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1, testMAC2))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})
		})

		Context("when VMI with collision is not running", func() {
			It("should not report collision if other VMI is Pending", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Pending),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should not report collision if other VMI is Succeeded", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Succeeded),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMIs are part of same migration", func() {
			Context("when successful target cleanup clears nested migration states", func() {
				var source, target *kubevirtv1.VirtualMachineInstance

				BeforeEach(func() {
					source = newVMI("source-ns", "source",
						withPhase(kubevirtv1.Running),
						withMACs(testMAC1),
						withMigrationUIDs("source-migration", "target-migration"),
						withLocalMigrationUID("source-migration"))
					target = newVMI("target-ns", "target",
						withPhase(kubevirtv1.Running),
						withMACs(testMAC1),
						withMigrationUIDs("source-migration", "target-migration"),
						withLocalMigrationUID("target-migration"))
					target.Status.MigrationState.Completed = true
				})

				DescribeTable("should preserve the exemption across target cleanup", func(reconcileSource bool) {
					var fakeClient client.Client
					reconciler, mockRecorder, fakeClient = setupReconciler(mockPoolManager, source, target)
					reconciledVMI := target
					if reconcileSource {
						reconciledVMI = source
					}
					req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(reconciledVMI)}

					_, err := reconciler.Reconcile(ctx, req)
					Expect(err).NotTo(HaveOccurred())
					Expect(mockRecorder.Events).To(BeEmpty())
					Expect(mockPoolManager.collisionMapUpdates).To(HaveLen(1))
					Expect(mockPoolManager.collisionMapUpdates[0].collisions).To(BeEmpty())

					updatedTarget := &kubevirtv1.VirtualMachineInstance{}
					Expect(fakeClient.Get(ctx, client.ObjectKeyFromObject(target), updatedTarget)).To(Succeed())
					updatedTarget.Status.MigrationState.SourceState = nil
					updatedTarget.Status.MigrationState.TargetState = nil
					Expect(fakeClient.Update(ctx, updatedTarget)).To(Succeed())

					_, err = reconciler.Reconcile(ctx, req)
					Expect(err).NotTo(HaveOccurred())
					Expect(mockRecorder.Events).To(BeEmpty())
					Expect(mockPoolManager.collisionMapUpdates).To(HaveLen(2))
					Expect(mockPoolManager.collisionMapUpdates[1].collisions).To(BeEmpty())
				},
					Entry("when reconciling the source", true),
					Entry("when reconciling the cleaned target", false),
				)

				DescribeTable("should still report an unrelated collider",
					func(reconcileSource bool, unrelatedMigrationUID string) {
						target.Status.MigrationState.SourceState = nil
						target.Status.MigrationState.TargetState = nil
						unrelated := newVMI(testNamespace, "unrelated",
							withPhase(kubevirtv1.Running),
							withMACs(testMAC1),
							withLocalMigrationUID(unrelatedMigrationUID))
						reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, source, target, unrelated)
						reconciledVMI := target
						if reconcileSource {
							reconciledVMI = source
						}

						_, err := reconciler.Reconcile(ctx, reconcile.Request{
							NamespacedName: client.ObjectKeyFromObject(reconciledVMI),
						})
						Expect(err).NotTo(HaveOccurred())
						Expect(mockPoolManager.collisionMapUpdates).To(Equal([]collisionMapUpdate{{
							objectRef: vmiObjectRef(reconciledVMI.Namespace, reconciledVMI.Name),
							collisions: map[string][]pool_manager.ObjectReference{
								testMAC1: {vmiObjectRef(unrelated.Namespace, unrelated.Name)},
							},
						}}))
						Expect(mockRecorder.Events).To(HaveLen(2))
						Expect(mockRecorder.Events).To(ConsistOf(
							And(
								HaveField("ObjectNamespace", reconciledVMI.Namespace),
								HaveField("ObjectName", reconciledVMI.Name),
								HaveField("Reason", "MACCollision"),
							),
							And(
								HaveField("ObjectNamespace", unrelated.Namespace),
								HaveField("ObjectName", unrelated.Name),
								HaveField("Reason", "MACCollision"),
							),
						))
					},
					Entry("without migration state, reconciling source", true, ""),
					Entry("without migration state, reconciling target", false, ""),
					Entry("with a different migration, reconciling source", true, "unrelated-migration"),
					Entry("with a different migration, reconciling target", false, "unrelated-migration"),
				)
			})

			It("should report collision when VMIs have different migration state fields", func() {
				migrationUID1 := "migration-123"
				migrationUID2 := "migration-456"
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs(migrationUID1, ""))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs("", migrationUID2))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should not report collision when both VMIs share source migration UID", func() {
				migrationUID := "migration-123"
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs(migrationUID, ""))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs(migrationUID, ""))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should not report collision when both VMIs share target migration UID", func() {
				migrationUID := "migration-123"
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs("", migrationUID))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs("", migrationUID))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should report collision when migration UIDs don't match", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs("migration-123", "migration-456"))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs("migration-678", "migration-91011"))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should report collision when one VMI is migrating and other is not", func() {
				migrationUID := "migration-123"
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1),
					withMigrationUIDs(migrationUID, ""))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: testNamespace,
						Name:      "vmi1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, testNamespace, "vmi1", testNamespace, "vmi2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})
		})

		Context("when filtering unmanaged namespaces", func() {
			It("should not report collision between managed and unmanaged namespace VMIs", func() {
				managedNamespace := "managed-ns"
				unmanagedNamespace := "unmanaged-ns"

				vmiManaged := newVMI(managedNamespace, "vmi-managed",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmiUnmanaged := newVMI(unmanagedNamespace, "vmi-unmanaged",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))

				mockPoolManager.managedNamespaces = map[string]bool{
					managedNamespace:   true,
					unmanagedNamespace: false,
				}
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmiManaged, vmiUnmanaged)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: managedNamespace,
						Name:      "vmi-managed",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockPoolManager.isVirtualMachineManagedCalls).To(ContainElement(managedNamespace))
				Expect(mockPoolManager.isVirtualMachineManagedCalls).To(ContainElement(unmanagedNamespace))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should filter out multiple unmanaged VMIs but detect managed collisions", func() {
				managedNS := "managed-ns"
				unmanagedNS1 := "unmanaged-ns-1"
				unmanagedNS2 := "unmanaged-ns-2"

				vmiManaged1 := newVMI(managedNS, "vmi-managed-1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmiManaged2 := newVMI(managedNS, "vmi-managed-2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmiUnmanaged1 := newVMI(unmanagedNS1, "vmi-unmanaged-1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmiUnmanaged2 := newVMI(unmanagedNS2, "vmi-unmanaged-2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))

				mockPoolManager.managedNamespaces = map[string]bool{
					managedNS:    true,
					unmanagedNS1: false,
					unmanagedNS2: false,
				}
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmiManaged1, vmiManaged2, vmiUnmanaged1, vmiUnmanaged2)

				req := reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: managedNS,
						Name:      "vmi-managed-1",
					},
				}

				result, err := reconciler.Reconcile(ctx, req)

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/%s, vmi/%s/%s",
					testMAC1, managedNS, "vmi-managed-1", managedNS, "vmi-managed-2")

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: managedNS,
					ObjectName:      "vmi-managed-1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: managedNS,
					ObjectName:      "vmi-managed-2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})
		})

		Context("cross-type VMI-Pod collision detection", func() {
			It("should detect collision between VMI and running Pod", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				pod := newTestPod(testNamespace, "colliding-pod",
					withPodPhase(corev1.PodRunning),
					withPodMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi, pod)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(1))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between pod/%s/colliding-pod, vmi/%s/%s",
					testMAC1, testNamespace, testNamespace, testVMIName)
				Expect(mockRecorder.Events[0]).To(Equal(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      testVMIName,
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should not detect collision with non-running Pod", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				pod := newTestPod(testNamespace, "pending-pod",
					withPodPhase(corev1.PodPending),
					withPodMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi, pod)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should filter out virt-launcher Pod", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				pod := newTestPod(testNamespace, "virt-launcher-pod",
					withPodPhase(corev1.PodRunning),
					withPodMACs(testMAC1),
					withVirtLauncherLabel())
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi, pod)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should detect collision with both VMIs and Pods for the same MAC", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				pod := newTestPod(testNamespace, "pod1",
					withPodPhase(corev1.PodRunning),
					withPodMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2, pod)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				Expect(mockRecorder.Events).To(HaveLen(2))
				expectedMessage := fmt.Sprintf("MAC %s: Collision between pod/%s/pod1, vmi/%s/vmi1, vmi/%s/vmi2",
					testMAC1, testNamespace, testNamespace, testNamespace)

				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi1",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
				Expect(mockRecorder.Events).To(ContainElement(MockEvent{
					ObjectNamespace: testNamespace,
					ObjectName:      "vmi2",
					Type:            "Warning",
					Reason:          "MACCollision",
					Message:         expectedMessage,
				}))
			})

			It("should filter out Pod from unmanaged namespace", func() {
				vmi := newVMI("managed-ns", testVMIName,
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				pod := newTestPod("unmanaged-ns", "pod1",
					withPodPhase(corev1.PodRunning),
					withPodMACs(testMAC1))
				mockPoolManager.managedNamespaces = map[string]bool{
					"managed-ns":   true,
					"unmanaged-ns": false,
				}
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi, pod)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: "managed-ns", Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})
		})

		Context("when VMI uses interfaces KubeMacPool does not allocate", func() {
			const ovnGeneratedMAC = "0a:58:0a:0a:00:03"

			It("should skip plugin-binding and bridge-on-pod MACs", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withPluginBindingPodNetworkMAC("pod", "l2bridge", ovnGeneratedMAC),
					withUnsupportedPodNetworkMAC("unused", testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should not index unnamed status MACs", func() {
				vmi := newVMI(testNamespace, testVMIName,
					withPhase(kubevirtv1.Running),
					withUnnamedStatusMAC(testMAC1))
				other := newVMI(testNamespace, "other",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi, other)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: testVMIName},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should not report collisions when two Running VMIs share an unsupported pod-network MAC", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withUnsupportedPodNetworkMAC("pod", ovnGeneratedMAC))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withUnsupportedPodNetworkMAC("pod", ovnGeneratedMAC))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).To(BeEmpty())
			})

			It("should clear collision tracking when the last supported NIC is unplugged", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withUnsupportedPodNetworkMAC("pod", ovnGeneratedMAC),
					withMultusMAC("sec", "nad1", testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMultusMAC("sec", "nad2", testMAC1))
				var fakeClient client.Client
				reconciler, mockRecorder, fakeClient = setupReconciler(mockPoolManager, vmi1, vmi2)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).NotTo(BeEmpty())

				vmi1Ref := vmiObjectRef(testNamespace, "vmi1")
				Expect(mockPoolManager.collisionMapUpdates).To(HaveLen(1))
				Expect(mockPoolManager.collisionMapUpdates[0].objectRef).To(Equal(vmi1Ref))
				Expect(mockPoolManager.collisionMapUpdates[0].collisions).To(HaveKey(testMAC1))

				updated := &kubevirtv1.VirtualMachineInstance{}
				Expect(fakeClient.Get(ctx, types.NamespacedName{Namespace: testNamespace, Name: "vmi1"}, updated)).To(Succeed())
				for i := range updated.Spec.Domain.Devices.Interfaces {
					if updated.Spec.Domain.Devices.Interfaces[i].Name == "sec" {
						updated.Spec.Domain.Devices.Interfaces[i].State = kubevirtv1.InterfaceStateAbsent
					}
				}
				remainingStatus := make([]kubevirtv1.VirtualMachineInstanceNetworkInterface, 0, len(updated.Status.Interfaces))
				for _, iface := range updated.Status.Interfaces {
					if iface.Name != "sec" {
						remainingStatus = append(remainingStatus, iface)
					}
				}
				updated.Status.Interfaces = remainingStatus
				Expect(fakeClient.Update(ctx, updated)).To(Succeed())

				result, err = reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockPoolManager.collisionMapUpdates).To(HaveLen(2))
				Expect(mockPoolManager.collisionMapUpdates[1].objectRef).To(Equal(vmi1Ref))
				Expect(mockPoolManager.collisionMapUpdates[1].collisions).To(BeNil())
			})

			It("should collide only on Multus MACs when mixed with unsupported pod-network", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withPluginBindingPodNetworkMAC("pod", "l2bridge", ovnGeneratedMAC),
					withMultusMAC("sec", "nad1", testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withUnsupportedPodNetworkMAC("pod", ovnGeneratedMAC),
					withMultusMAC("sec", "nad2", testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))

				expectedMessage := fmt.Sprintf("MAC %s: Collision between vmi/%s/vmi1, vmi/%s/vmi2",
					testMAC1, testNamespace, testNamespace)
				Expect(mockRecorder.Events).To(ConsistOf(
					MockEvent{
						ObjectNamespace: testNamespace,
						ObjectName:      "vmi1",
						Type:            "Warning",
						Reason:          "MACCollision",
						Message:         expectedMessage,
					},
					MockEvent{
						ObjectNamespace: testNamespace,
						ObjectName:      "vmi2",
						Type:            "Warning",
						Reason:          "MACCollision",
						Message:         expectedMessage,
					},
				))
			})

			It("should still detect masquerade MAC collisions", func() {
				vmi1 := newVMI(testNamespace, "vmi1",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				vmi2 := newVMI(testNamespace, "vmi2",
					withPhase(kubevirtv1.Running),
					withMACs(testMAC1))
				reconciler, mockRecorder, _ = setupReconciler(mockPoolManager, vmi1, vmi2)

				result, err := reconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: "vmi1"},
				})

				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(Equal(reconcile.Result{}))
				Expect(mockRecorder.Events).NotTo(BeEmpty())
			})
		})
	})
})
