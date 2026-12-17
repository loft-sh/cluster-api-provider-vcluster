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

package v1alpha1

import (
	infrastructurev1alpha1 "github.com/loft-sh/cluster-api-provider-vcluster/api/infrastructure/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// VClusterTemplateSpec defines the desired state of VClusterTemplate.
type VClusterTemplateSpec struct {
	// Template is the template Cluster API creates the control plane VCluster from.
	Template VClusterTemplateResource `json:"template"`
}

// VClusterTemplateResource describes the data needed to create a VCluster from a template.
type VClusterTemplateResource struct {
	// Metadata holds labels and annotations that are copied to the created VCluster.
	// +optional
	Metadata clusterv1.ObjectMeta `json:"metadata,omitempty"`

	// Spec is the specification of the created VCluster.
	// +optional
	Spec infrastructurev1alpha1.VClusterSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=vclustertemplates,scope=Namespaced,categories=cluster-api
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// VClusterTemplate is the Schema for the vclustertemplates API. It is referenced by a
// ClusterClass to stamp out a VCluster for every Cluster that uses the class.
type VClusterTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec VClusterTemplateSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// VClusterTemplateList contains a list of VClusterTemplate.
type VClusterTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VClusterTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VClusterTemplate{}, &VClusterTemplateList{})
}
