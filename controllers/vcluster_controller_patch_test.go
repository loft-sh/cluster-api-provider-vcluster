package controllers

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestClusterOwnerRef(t *testing.T) {
	tests := []struct {
		name      string
		ownerRefs []metav1.OwnerReference
		want      string
	}{
		{
			name:      "cluster without controller flag",
			ownerRefs: []metav1.OwnerReference{{APIVersion: "cluster.x-k8s.io/v1beta2", Kind: "Cluster", Name: "a", Controller: ptr.To(false)}},
			want:      "a",
		},
		{
			name:      "cluster with controller flag",
			ownerRefs: []metav1.OwnerReference{{APIVersion: "cluster.x-k8s.io/v1beta1", Kind: "Cluster", Name: "b", Controller: ptr.To(true)}},
			want:      "b",
		},
		{
			name: "cluster of another group is ignored",
			ownerRefs: []metav1.OwnerReference{
				{APIVersion: "example.com/v1", Kind: "Cluster", Name: "other", Controller: ptr.To(true)},
				{APIVersion: "cluster.x-k8s.io/v1beta2", Kind: "Cluster", Name: "c"},
			},
			want: "c",
		},
		{
			name:      "no cluster owner",
			ownerRefs: []metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "d"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clusterOwnerRef(&metav1.ObjectMeta{OwnerReferences: tt.ownerRefs})
			if tt.want == "" {
				if got != nil {
					t.Fatalf("expected no owner reference, got %s", got.Name)
				}
				return
			}
			if got == nil || got.Name != tt.want {
				t.Fatalf("expected owner reference %q, got %v", tt.want, got)
			}
		})
	}
}
