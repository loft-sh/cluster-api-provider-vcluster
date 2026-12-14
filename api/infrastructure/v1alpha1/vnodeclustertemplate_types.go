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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// VNodeClusterTemplateSpec defines the desired state of VNodeClusterTemplate.
type VNodeClusterTemplateSpec struct {
	// Template is the template Cluster API creates the VNodeCluster from.
	Template VNodeClusterTemplateResource `json:"template"`
}

// VNodeClusterTemplateResource describes the data needed to create a VNodeCluster from a template.
type VNodeClusterTemplateResource struct {
	// Metadata holds labels and annotations that are copied to the created VNodeCluster.
	// +optional
	Metadata clusterv1.ObjectMeta `json:"metadata,omitempty"`

	// Spec is the specification of the created VNodeCluster.
	// +optional
	Spec VNodeClusterSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=vnodeclustertemplates,scope=Namespaced,categories=cluster-api
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// VNodeClusterTemplate is the Schema for the vnodeclustertemplates API. It is referenced by a
// ClusterClass to stamp out a VNodeCluster for every Cluster that uses the class.
type VNodeClusterTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec VNodeClusterTemplateSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// VNodeClusterTemplateList contains a list of VNodeClusterTemplate.
type VNodeClusterTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VNodeClusterTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VNodeClusterTemplate{}, &VNodeClusterTemplateList{})
}
