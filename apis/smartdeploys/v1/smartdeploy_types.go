/*
Copyright 2025.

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

package v1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// SmartdeploySpec defines the desired state of Smartdeploy
type SmartdeploySpec struct {
	Replicas int32 `json:"replicas,omitempty"` //期望副本数

	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	Template corev1.PodTemplateSpec `json:"template,omitempty"` //管理的pod列表
}

// SmartdeployStatus defines the observed state of Smartdeploy
type SmartdeployStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	CurrentReplicas int32 `json:"currentReplicas,omitempty"` //当前pod总数
	ReadyReplicas   int32 `json:"readyReplicas,omitempty"`   //就绪pod总数
	DesiredReplicas int32 `json:"desiredReplicas,omitempty"` //期望pod总数
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:resource:shortName=sd
//+kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyReplicas`
//+kubebuilder:printcolumn:name="Desired",type=integer,JSONPath=`.status.desiredReplicas`
//+kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Smartdeploy is the Schema for the smartdeploys API
type Smartdeploy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   SmartdeploySpec   `json:"spec,omitempty"`
	Status SmartdeployStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// SmartdeployList contains a list of Smartdeploy
type SmartdeployList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Smartdeploy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Smartdeploy{}, &SmartdeployList{})
}
