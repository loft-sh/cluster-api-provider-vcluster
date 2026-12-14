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
	"fmt"
	"time"

	"github.com/blang/semver/v4"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/client-go/rest"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"

	controlplanev1alpha1 "github.com/loft-sh/cluster-api-provider-vcluster/api/controlplane/v1alpha1"
	infrastructurev1alpha1 "github.com/loft-sh/cluster-api-provider-vcluster/api/infrastructure/v1alpha1"
	"github.com/loft-sh/cluster-api-provider-vcluster/pkg/util/conditions"
	"github.com/loft-sh/cluster-api-provider-vcluster/pkg/util/patch"
)

const vClusterKind = "VCluster"

// getOwnerCluster returns the Cluster that owns the given VCluster, or nil if there is none.
func (r *GenericReconciler) getOwnerCluster(ctx context.Context, vCluster GenericVCluster) (*clusterv1.Cluster, error) {
	for _, ownerRef := range vCluster.GetOwnerReferences() {
		if ownerRef.Kind != clusterv1.ClusterKind {
			continue
		}

		cluster := &clusterv1.Cluster{}
		err := r.Client.Get(ctx, types.NamespacedName{Namespace: vCluster.GetNamespace(), Name: ownerRef.Name}, cluster)
		if err != nil {
			if kerrors.IsNotFound(err) {
				return nil, nil
			}

			return nil, err
		}

		return cluster, nil
	}

	return nil, nil
}

// isControlPlaneDelegated returns true if the given VCluster is the infrastructure of the Cluster
// while another VCluster object is its control plane. A Cluster with a managed topology always
// gets two separate objects, so that is what a ClusterClass using a VClusterTemplate for both the
// infrastructure and the control plane ends up with.
func (r *GenericReconciler) isControlPlaneDelegated(cluster *clusterv1.Cluster, vCluster GenericVCluster) (bool, error) {
	gvk, err := apiutil.GVKForObject(vCluster, r.Scheme)
	if err != nil {
		return false, fmt.Errorf("get group version kind: %w", err)
	}

	infrastructureRef := cluster.Spec.InfrastructureRef
	if infrastructureRef.Kind != vClusterKind || infrastructureRef.APIGroup != gvk.Group || infrastructureRef.Name != vCluster.GetName() {
		return false, nil
	}

	controlPlaneRef := cluster.Spec.ControlPlaneRef
	if controlPlaneRef.Kind != vClusterKind {
		return false, nil
	}
	if controlPlaneRef.APIGroup != infrastructurev1alpha1.GroupVersion.Group && controlPlaneRef.APIGroup != controlplanev1alpha1.GroupVersion.Group {
		return false, nil
	}

	// the same object is used for both, this is what the non topology cluster template does
	return controlPlaneRef.APIGroup != gvk.Group || controlPlaneRef.Name != vCluster.GetName(), nil
}

// reconcileDelegated reconciles a VCluster that is only the infrastructure of a Cluster whose
// control plane is another VCluster. Nothing is deployed for it, it mirrors the state of the
// control plane VCluster so that Cluster API sees the infrastructure as provisioned.
func (r *GenericReconciler) reconcileDelegated(ctx context.Context, cluster *clusterv1.Cluster, vCluster GenericVCluster) (_ ctrl.Result, reterr error) {
	patchHelper, err := patch.NewHelper(vCluster, r.Client)
	if err != nil {
		return ctrl.Result{}, err
	}
	defer func() {
		r.reconcilePhase(vCluster)

		patchOpts := []patch.Option{}
		if reterr == nil {
			patchOpts = append(patchOpts, patch.WithStatusObservedGeneration{})
		}
		if err := patchCluster(ctx, patchHelper, vCluster, patchOpts...); err != nil {
			reterr = utilerrors.NewAggregate([]error{reterr, err})
		}
	}()

	var controlPlane GenericVCluster
	if cluster.Spec.ControlPlaneRef.APIGroup == controlplanev1alpha1.GroupVersion.Group {
		controlPlane = &controlplanev1alpha1.VCluster{}
	} else {
		controlPlane = &infrastructurev1alpha1.VCluster{}
	}

	status := vCluster.GetStatus()
	err = r.Client.Get(ctx, types.NamespacedName{Namespace: vCluster.GetNamespace(), Name: cluster.Spec.ControlPlaneRef.Name}, controlPlane)
	if err != nil {
		if !kerrors.IsNotFound(err) {
			return ctrl.Result{}, fmt.Errorf("get control plane vcluster: %w", err)
		}

		// keep what we mirrored before, Cluster API expects a provisioned infrastructure to stay provisioned
		r.Log.Info("control plane vCluster not found",
			"namespace", vCluster.GetNamespace(),
			"name", vCluster.GetName(),
			"controlPlane", cluster.Spec.ControlPlaneRef.Name,
		)
		return ctrl.Result{RequeueAfter: time.Second * 5}, nil
	}

	if endpoint := controlPlane.GetSpec().ControlPlaneEndpoint; endpoint != nil && endpoint.Host != "" {
		vCluster.GetSpec().ControlPlaneEndpoint = endpoint.DeepCopy()
	}
	status.Ready = controlPlane.GetStatus().Ready
	status.Initialized = controlPlane.GetStatus().Initialized
	status.Version = controlPlane.GetStatus().Version
	for _, conditionType := range []infrastructurev1alpha1.ConditionType{
		infrastructurev1alpha1.KubeconfigReadyCondition,
		infrastructurev1alpha1.ControlPlaneInitializedCondition,
	} {
		if conditions.IsTrue(controlPlane, conditionType) {
			conditions.MarkTrue(vCluster, conditionType)
		} else {
			conditions.MarkFalse(vCluster, conditionType, "WaitingForControlPlane", infrastructurev1alpha1.ConditionSeverityInfo, "waiting for control plane vCluster %s", controlPlane.GetName())
		}
	}

	if !status.Ready {
		return ctrl.Result{RequeueAfter: time.Second * 5}, nil
	}

	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

// reconcileVersion writes the Kubernetes version of the virtual cluster into status.version. The
// last known version is kept if the virtual cluster cannot be asked for it.
func (r *GenericReconciler) reconcileVersion(vCluster GenericVCluster, restConfig *rest.Config) {
	restConfig = rest.CopyConfig(restConfig)
	restConfig.Timeout = 10 * time.Second

	kubeClient, err := r.ClientConfigGetter.NewForConfig(restConfig)
	if err != nil {
		r.Log.V(1).Info("version check failed", "err", err)
		return
	}

	serverVersion, err := kubeClient.Discovery().ServerVersion()
	if err != nil {
		r.Log.V(1).Info("version check failed", "err", err)
		return
	}

	version := observedVersion(vCluster.GetSpec().Version, serverVersion.GitVersion)
	if version != "" {
		vCluster.GetStatus().Version = version
	}
}

// observedVersion converts the version an API server reports into the value for status.version.
//
// Cluster API regards a control plane as upgrading as long as spec.version and status.version
// differ, and that includes the build metadata. Distros add their own (v1.32.1+k3s1), which would
// never match the plain version of a topology, so if the reported version is the desired one it is
// returned exactly as it was requested, and without the build metadata otherwise.
func observedVersion(desired, reported string) string {
	reportedVersion, err := semver.ParseTolerant(reported)
	if err != nil {
		return ""
	}

	if desired != "" {
		desiredVersion, err := semver.ParseTolerant(desired)
		if err == nil && desiredVersion.Compare(reportedVersion) == 0 {
			return desired
		}
	}

	reportedVersion.Build = nil
	return "v" + reportedVersion.String()
}
