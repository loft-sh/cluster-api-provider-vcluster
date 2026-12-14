/*
Copyright 2022.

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

package controllers

import (
	"context"
	"testing"
	"time"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/version"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes"
	fakeclientset "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	controlplanev1alpha1 "github.com/loft-sh/cluster-api-provider-vcluster/api/controlplane/v1alpha1"
	infrastructurev1alpha1 "github.com/loft-sh/cluster-api-provider-vcluster/api/infrastructure/v1alpha1"
	"github.com/loft-sh/cluster-api-provider-vcluster/pkg/helm"
	"github.com/loft-sh/cluster-api-provider-vcluster/pkg/util/conditions"
)

type staticConfigGetter struct {
	client kubernetes.Interface
}

func (s *staticConfigGetter) NewForConfig(_ *rest.Config) (kubernetes.Interface, error) {
	return s.client, nil
}

func TestObservedVersion(t *testing.T) {
	tests := []struct {
		name     string
		desired  string
		reported string
		expected string
	}{
		{name: "no desired version", reported: "v1.32.1", expected: "v1.32.1"},
		{name: "build metadata is dropped", reported: "v1.32.1+k3s1", expected: "v1.32.1"},
		{name: "desired version reached", desired: "v1.32.1", reported: "v1.32.1+k3s1", expected: "v1.32.1"},
		{name: "desired version is returned as requested", desired: "1.32.1", reported: "v1.32.1", expected: "1.32.1"},
		{name: "desired build metadata is kept", desired: "v1.32.1+k3s1", reported: "v1.32.1+k3s1", expected: "v1.32.1+k3s1"},
		{name: "upgrade pending", desired: "v1.33.0", reported: "v1.32.1+k3s1", expected: "v1.32.1"},
		{name: "pre release is kept", desired: "v1.33.0", reported: "v1.33.0-rc.1", expected: "v1.33.0-rc.1"},
		{name: "unparsable desired version", desired: "latest", reported: "v1.32.1", expected: "v1.32.1"},
		{name: "unparsable reported version", desired: "v1.32.1", reported: "unknown", expected: ""},
		{name: "empty reported version", desired: "v1.32.1", reported: "", expected: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if actual := observedVersion(test.desired, test.reported); actual != test.expected {
				t.Fatalf("expected %q, got %q", test.expected, actual)
			}
		})
	}
}

func TestReconcileVersion(t *testing.T) {
	clientset := fakeclientset.NewSimpleClientset()
	clientset.Discovery().(*fakediscovery.FakeDiscovery).FakedServerVersion = &version.Info{GitVersion: "v1.32.1+k3s1"}
	r := &GenericReconciler{
		Log:                logr.Discard(),
		ClientConfigGetter: &staticConfigGetter{client: clientset},
	}

	vCluster := &controlplanev1alpha1.VCluster{}
	vCluster.Spec.Version = "v1.33.0"
	r.reconcileVersion(vCluster, &rest.Config{})
	if vCluster.Status.Version != "v1.32.1" {
		t.Fatalf("expected v1.32.1, got %q", vCluster.Status.Version)
	}

	// a version we cannot make sense of must not wipe the last known one
	clientset.Discovery().(*fakediscovery.FakeDiscovery).FakedServerVersion = &version.Info{GitVersion: "unknown"}
	r.reconcileVersion(vCluster, &rest.Config{})
	if vCluster.Status.Version != "v1.32.1" {
		t.Fatalf("expected v1.32.1 to be kept, got %q", vCluster.Status.Version)
	}
}

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()

	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{
		infrastructurev1alpha1.AddToScheme,
		controlplanev1alpha1.AddToScheme,
		clusterv1.AddToScheme,
	} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	return scheme
}

func TestIsControlPlaneDelegated(t *testing.T) {
	infraGroup := infrastructurev1alpha1.GroupVersion.Group
	controlPlaneGroup := controlplanev1alpha1.GroupVersion.Group
	ref := func(group, kind, name string) clusterv1.ContractVersionedObjectReference {
		return clusterv1.ContractVersionedObjectReference{APIGroup: group, Kind: kind, Name: name}
	}
	infraVCluster := func(name string) GenericVCluster {
		return &infrastructurev1alpha1.VCluster{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
	}

	tests := []struct {
		name              string
		vCluster          GenericVCluster
		infrastructureRef clusterv1.ContractVersionedObjectReference
		controlPlaneRef   clusterv1.ContractVersionedObjectReference
		expected          bool
	}{
		{
			name:              "same object is infrastructure and control plane",
			vCluster:          infraVCluster("test"),
			infrastructureRef: ref(infraGroup, "VCluster", "test"),
			controlPlaneRef:   ref(infraGroup, "VCluster", "test"),
		},
		{
			name:              "control plane vcluster in the other group with the same name",
			vCluster:          infraVCluster("test"),
			infrastructureRef: ref(infraGroup, "VCluster", "test"),
			controlPlaneRef:   ref(controlPlaneGroup, "VCluster", "test"),
			expected:          true,
		},
		{
			name:              "control plane vcluster in the same group with another name",
			vCluster:          infraVCluster("test-infra"),
			infrastructureRef: ref(infraGroup, "VCluster", "test-infra"),
			controlPlaneRef:   ref(infraGroup, "VCluster", "test-cp"),
			expected:          true,
		},
		{
			name:              "control plane of another provider",
			vCluster:          infraVCluster("test"),
			infrastructureRef: ref(infraGroup, "VCluster", "test"),
			controlPlaneRef:   ref(controlPlaneGroup, "KubeadmControlPlane", "test"),
		},
		{
			name:              "no control plane",
			vCluster:          infraVCluster("test"),
			infrastructureRef: ref(infraGroup, "VCluster", "test"),
		},
		{
			name:              "the control plane vcluster itself",
			vCluster:          &controlplanev1alpha1.VCluster{ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"}},
			infrastructureRef: ref(infraGroup, "VCluster", "test"),
			controlPlaneRef:   ref(controlPlaneGroup, "VCluster", "test"),
		},
		{
			name:              "infrastructure of another provider",
			vCluster:          &controlplanev1alpha1.VCluster{ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"}},
			infrastructureRef: ref(infraGroup, "VNodeCluster", "test"),
			controlPlaneRef:   ref(controlPlaneGroup, "VCluster", "test"),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := &GenericReconciler{Scheme: testScheme(t)}
			cluster := &clusterv1.Cluster{}
			cluster.Spec.InfrastructureRef = test.infrastructureRef
			cluster.Spec.ControlPlaneRef = test.controlPlaneRef

			actual, err := r.isControlPlaneDelegated(cluster, test.vCluster)
			if err != nil {
				t.Fatal(err)
			}
			if actual != test.expected {
				t.Fatalf("expected %v, got %v", test.expected, actual)
			}
		})
	}
}

// failingHelmClient makes sure that a delegated VCluster never touches a Helm release.
type failingHelmClient struct {
	t *testing.T
}

func (f *failingHelmClient) Install(_, _ string, _ helm.UpgradeOptions) error {
	f.t.Fatal("unexpected helm install")
	return nil
}

func (f *failingHelmClient) Upgrade(_, _ string, _ helm.UpgradeOptions) error {
	f.t.Fatal("unexpected helm upgrade")
	return nil
}

func (f *failingHelmClient) Rollback(_, _ string, _ string) error {
	f.t.Fatal("unexpected helm rollback")
	return nil
}

func (f *failingHelmClient) Delete(_, _ string) error {
	f.t.Fatal("unexpected helm delete")
	return nil
}

func (f *failingHelmClient) Exists(_, _ string) (bool, error) {
	f.t.Fatal("unexpected helm exists")
	return false, nil
}

func TestReconcileDelegatedInfrastructure(t *testing.T) {
	ctx := context.Background()
	scheme := testScheme(t)

	cluster := &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default", UID: "cluster-uid"},
		Spec: clusterv1.ClusterSpec{
			InfrastructureRef: clusterv1.ContractVersionedObjectReference{
				APIGroup: infrastructurev1alpha1.GroupVersion.Group,
				Kind:     "VCluster",
				Name:     "test",
			},
			ControlPlaneRef: clusterv1.ContractVersionedObjectReference{
				APIGroup: controlplanev1alpha1.GroupVersion.Group,
				Kind:     "VCluster",
				Name:     "test",
			},
		},
	}
	ownerReferences := []metav1.OwnerReference{{
		APIVersion: clusterv1.GroupVersion.String(),
		Kind:       clusterv1.ClusterKind,
		Name:       cluster.Name,
		UID:        cluster.UID,
	}}
	infrastructure := &infrastructurev1alpha1.VCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default", OwnerReferences: ownerReferences},
	}
	controlPlane := &controlplanev1alpha1.VCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default", OwnerReferences: ownerReferences},
	}

	kubeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cluster, infrastructure, controlPlane).
		WithStatusSubresource(infrastructure, controlPlane).
		Build()
	r := &GenericReconciler{
		Client:            kubeClient,
		HelmClient:        &failingHelmClient{t: t},
		Log:               logr.Discard(),
		Scheme:            scheme,
		clusterKindExists: true,
		New: func() GenericVCluster {
			return &infrastructurev1alpha1.VCluster{}
		},
	}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(infrastructure)}

	// the control plane is not there yet, so the infrastructure has to wait
	result, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.RequeueAfter != 5*time.Second {
		t.Fatalf("expected a requeue after 5s, got %v", result.RequeueAfter)
	}
	actual := &infrastructurev1alpha1.VCluster{}
	if err := kubeClient.Get(ctx, req.NamespacedName, actual); err != nil {
		t.Fatal(err)
	}
	if actual.Status.Ready || actual.Status.Phase != infrastructurev1alpha1.VirtualClusterPending {
		t.Fatalf("expected a pending infrastructure, got ready=%v phase=%q", actual.Status.Ready, actual.Status.Phase)
	}
	if len(actual.Finalizers) != 0 {
		t.Fatalf("expected no finalizers, got %v", actual.Finalizers)
	}

	// the control plane came up
	if err := kubeClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: "test"}, controlPlane); err != nil {
		t.Fatal(err)
	}
	controlPlane.Spec.ControlPlaneEndpoint = &clusterv1.APIEndpoint{Host: "10.0.0.1", Port: 443}
	if err := kubeClient.Update(ctx, controlPlane); err != nil {
		t.Fatal(err)
	}
	controlPlane.Status.Ready = true
	controlPlane.Status.Initialized = true
	controlPlane.Status.Version = "v1.32.1"
	conditions.MarkTrue(controlPlane, infrastructurev1alpha1.KubeconfigReadyCondition)
	conditions.MarkTrue(controlPlane, infrastructurev1alpha1.ControlPlaneInitializedCondition)
	if err := kubeClient.Status().Update(ctx, controlPlane); err != nil {
		t.Fatal(err)
	}

	result, err = r.Reconcile(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.RequeueAfter != time.Minute {
		t.Fatalf("expected a requeue after 1m, got %v", result.RequeueAfter)
	}
	if err := kubeClient.Get(ctx, req.NamespacedName, actual); err != nil {
		t.Fatal(err)
	}
	if actual.Spec.ControlPlaneEndpoint == nil || actual.Spec.ControlPlaneEndpoint.Host != "10.0.0.1" || actual.Spec.ControlPlaneEndpoint.Port != 443 {
		t.Fatalf("unexpected control plane endpoint %#v", actual.Spec.ControlPlaneEndpoint)
	}
	if !actual.Status.Ready || !actual.Status.Initialized || actual.Status.Version != "v1.32.1" {
		t.Fatalf("unexpected status %#v", actual.Status)
	}
	if actual.Status.Phase != infrastructurev1alpha1.VirtualClusterDeployed {
		t.Fatalf("expected phase Deployed, got %q", actual.Status.Phase)
	}
	if !conditions.IsTrue(actual, infrastructurev1alpha1.ReadyCondition) {
		t.Fatalf("expected the ready condition to be true, got %#v", actual.Status.Conditions)
	}
}
